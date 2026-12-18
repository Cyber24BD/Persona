// Command androidtool provides cross-platform Android build, packaging, and
// device helpers for Persona. The Taskfile delegates to this tool so the same
// commands work on Windows, Linux, and macOS without a Unix shell.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "compile":
		err = cmdCompile(args)
	case "assemble":
		err = cmdAssemble(args)
	case "run-apk":
		err = cmdRunAPK(args)
	case "adb":
		err = cmdADB(args)
	case "ensure-emulator":
		err = cmdEnsureEmulator(args)
	case "logs":
		err = cmdLogs(args)
	case "studio":
		err = cmdStudio(args)
	case "check-deps":
		err = cmdCheckDeps()
	case "clean":
		err = cmdClean(args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "androidtool:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage: androidtool <command> [flags]

Commands:
  compile           Compile the Go shared library (libwails.so) with the NDK
  assemble          Run Gradle to build an APK or AAB and copy it to bin/
  ensure-emulator   Start an Android emulator, creating an AVD if needed
  run-apk           Install and launch an APK on an emulator or device
  adb               Run adb with the remaining arguments
  check-deps        Check that Go, JDK, Android SDK, NDK, adb and emulator are installed
  logs              Stream logcat filtered to Persona/Wails
  studio            Open build/android in Android Studio
  clean             Remove Android build outputs`)
}

// ---------------------------------------------------------------------------
// Repository / toolchain discovery
// ---------------------------------------------------------------------------

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find the Persona repository root (go.mod)")
		}
		dir = parent
	}
}

func androidDir() (string, error) {
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "build", "android"), nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func firstDir(candidates ...string) string {
	for _, c := range candidates {
		if c != "" && isDir(c) {
			return c
		}
	}
	return ""
}

func findSDK() string {
	if v := os.Getenv("ANDROID_HOME"); v != "" && isDir(v) {
		return v
	}
	if v := os.Getenv("ANDROID_SDK_ROOT"); v != "" && isDir(v) {
		return v
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		candidates = []string{
			filepath.Join(local, "Android", "Sdk"),
			filepath.Join(home, "AppData", "Local", "Android", "Sdk"),
			`C:\Android\Sdk`,
		}
	case "darwin":
		candidates = []string{
			filepath.Join(home, "Library", "Android", "sdk"),
		}
	default:
		candidates = []string{
			filepath.Join(home, "Android", "Sdk"),
			filepath.Join(home, "Android", "sdk"),
			"/usr/lib/android-sdk",
		}
	}
	return firstDir(candidates...)
}

func requireSDK() (string, error) {
	sdk := findSDK()
	if sdk == "" {
		return "", errors.New("Android SDK not found: set ANDROID_HOME (or ANDROID_SDK_ROOT)")
	}
	return sdk, nil
}

func versionParts(s string) []int {
	re := regexp.MustCompile(`\d+`)
	var out []int
	for _, m := range re.FindAllString(s, -1) {
		n, _ := strconv.Atoi(m)
		out = append(out, n)
	}
	return out
}

func compareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func newestSubdir(parent string, preferRe string) string {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if preferRe != "" && !regexp.MustCompile(preferRe).MatchString(e.Name()) {
			continue
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		return ""
	}
	sort.Slice(names, func(i, j int) bool { return compareVersions(names[i], names[j]) < 0 })
	return filepath.Join(parent, names[len(names)-1])
}

func findNDK(sdk string) (string, error) {
	if v := os.Getenv("ANDROID_NDK_HOME"); v != "" {
		if isDir(v) {
			return v, nil
		}
		return "", fmt.Errorf("ANDROID_NDK_HOME does not exist: %s", v)
	}
	if v := os.Getenv("ANDROID_NDK_ROOT"); v != "" && isDir(v) {
		return v, nil
	}
	if sdk != "" {
		if dir := newestSubdir(filepath.Join(sdk, "ndk"), ""); dir != "" {
			return dir, nil
		}
	}
	return "", errors.New("Android NDK not found: install an NDK (for example ndk;26.3.11579264) or set ANDROID_NDK_HOME")
}

func ndkHostTag() string {
	switch runtime.GOOS {
	case "windows":
		return "windows-x86_64"
	case "darwin":
		return "darwin-x86_64"
	default:
		return "linux-x86_64"
	}
}

func compilers(ndk, goarch string, minSDK int) (cc, cxx string, abi string, err error) {
	bin := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", ndkHostTag(), "bin")
	var triple string
	switch goarch {
	case "arm64":
		triple = "aarch64-linux-android"
		abi = "arm64-v8a"
	case "amd64":
		triple = "x86_64-linux-android"
		abi = "x86_64"
	default:
		return "", "", "", fmt.Errorf("unsupported Android Go architecture %q (use arm64 or amd64)", goarch)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".cmd"
	}
	cc = filepath.Join(bin, fmt.Sprintf("%s%d-clang%s", triple, minSDK, suffix))
	cxx = filepath.Join(bin, fmt.Sprintf("%s%d-clang++%s", triple, minSDK, suffix))
	if !fileExists(cc) {
		return "", "", "", fmt.Errorf("NDK compiler not found: %s", cc)
	}
	return cc, cxx, abi, nil
}

func javaHome() string {
	if v := os.Getenv("JAVA_HOME"); v != "" && isDir(v) {
		return v
	}
	if p, err := exec.LookPath("java"); err == nil {
		bin := filepath.Dir(p)
		home := filepath.Dir(bin)
		if isDir(filepath.Join(home, "bin")) {
			return home
		}
	}
	return ""
}

func withToolEnv(base []string) []string {
	env := append([]string{}, base...)
	set := func(key, val string) {
		if val == "" {
			return
		}
		prefix := strings.ToUpper(key) + "="
		replaced := false
		for i, kv := range env {
			if strings.HasPrefix(strings.ToUpper(kv), prefix) {
				env[i] = key + "=" + val
				replaced = true
				break
			}
		}
		if !replaced {
			env = append(env, key+"="+val)
		}
	}
	if sdk := findSDK(); sdk != "" {
		set("ANDROID_HOME", sdk)
		set("ANDROID_SDK_ROOT", sdk)
	}
	if jh := javaHome(); jh != "" {
		set("JAVA_HOME", jh)
		pathKey := "PATH"
		if runtime.GOOS == "windows" {
			// Windows env keys are case-insensitive; keep the existing key.
			for _, kv := range env {
				if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
					pathKey = kv[:strings.Index(kv, "=")]
					break
				}
			}
		}
		javaBin := filepath.Join(jh, "bin")
		for i, kv := range env {
			if strings.HasPrefix(strings.ToUpper(kv), strings.ToUpper(pathKey)+"=") {
				env[i] = kv + string(os.PathListSeparator) + javaBin
				break
			}
		}
	}
	return env
}

// ---------------------------------------------------------------------------
// compile
// ---------------------------------------------------------------------------

func cmdCompile(args []string) error {
	fs := flag.NewFlagSet("compile", flag.ContinueOnError)
	arch := fs.String("arch", "host", "target architecture: arm64, amd64, or host")
	production := fs.Bool("production", false, "build a production release")
	minSDK := fs.Int("min-sdk", 21, "Android API level passed to the NDK compiler")
	clean := fs.Bool("clean", true, "remove libwails.so for other ABIs before compiling (use -clean=false for fat builds)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	root, err := repoRoot()
	if err != nil {
		return err
	}
	sdk, err := requireSDK()
	if err != nil {
		return err
	}
	ndk, err := findNDK(sdk)
	if err != nil {
		return err
	}

	goarch := strings.ToLower(strings.TrimSpace(*arch))
	if goarch == "" || goarch == "host" {
		goarch = runtime.GOARCH
	}
	switch goarch {
	case "x86_64":
		goarch = "amd64"
	case "aarch64":
		goarch = "arm64"
	}
	cc, cxx, abi, err := compilers(ndk, goarch, *minSDK)
	if err != nil {
		return err
	}

	if !fileExists(filepath.Join(root, "frontend", "dist", "index.html")) {
		return errors.New("frontend/dist is missing: build the frontend before compiling Android (wails3 task android:build does this automatically)")
	}

	jniRoot := filepath.Join(root, "build", "android", "app", "src", "main", "jniLibs")
	if *clean {
		for _, other := range []string{"arm64-v8a", "x86_64"} {
			if other == abi {
				continue
			}
			_ = os.RemoveAll(filepath.Join(jniRoot, other))
		}
	}
	outDir := filepath.Join(jniRoot, abi)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	out := filepath.Join(outDir, "libwails.so")

	buildArgs := []string{"build", "-buildmode=c-shared", "-buildvcs=false"}
	if *production {
		buildArgs = append(buildArgs, "-tags", "production,android,sqlite_fts5", "-trimpath", "-ldflags=-w -s")
	} else {
		buildArgs = append(buildArgs, "-tags", "android,debug,sqlite_fts5", "-gcflags=all=-l")
	}
	buildArgs = append(buildArgs, "-o", out, ".")

	cmd := exec.Command("go", buildArgs...)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	env := withToolEnv(os.Environ())
	env = setEnv(env, "CGO_ENABLED", "1")
	env = setEnv(env, "GOOS", "android")
	env = setEnv(env, "GOARCH", goarch)
	env = setEnv(env, "CC", cc)
	env = setEnv(env, "CXX", cxx)
	cmd.Env = env
	fmt.Printf("Compiling libwails.so for %s (%s)\n", goarch, abi)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build failed: %w", err)
	}
	// Go may emit a C header next to the .so; jniLibs only needs the library.
	_ = os.Remove(strings.TrimSuffix(out, ".so") + ".h")
	info, err := os.Stat(out)
	if err != nil {
		return fmt.Errorf("compiled library missing: %w", err)
	}
	fmt.Printf("Built %s (%d bytes)\n", out, info.Size())
	return nil
}

func setEnv(env []string, key, val string) []string {
	prefix := strings.ToUpper(key) + "="
	for i, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), prefix) {
			env[i] = key + "=" + val
			return env
		}
	}
	return append(env, key+"="+val)
}

// ---------------------------------------------------------------------------
// assemble
// ---------------------------------------------------------------------------

func cmdAssemble(args []string) error {
	fs := flag.NewFlagSet("assemble", flag.ContinueOnError)
	variant := fs.String("variant", "release", "debug or release")
	kind := fs.String("type", "apk", "apk or aab")
	appName := fs.String("app-name", "persona", "output artifact base name")
	binDir := fs.String("bin-dir", "bin", "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *variant != "debug" && *variant != "release" {
		return fmt.Errorf("invalid variant %q (use debug or release)", *variant)
	}
	if *kind != "apk" && *kind != "aab" {
		return fmt.Errorf("invalid type %q (use apk or aab)", *kind)
	}

	root, err := repoRoot()
	if err != nil {
		return err
	}
	adir := filepath.Join(root, "build", "android")
	if _, err := requireSDK(); err != nil {
		return err
	}
	if javaHome() == "" {
		return errors.New("Java not found: install JDK 21 and set JAVA_HOME (or put java on PATH)")
	}

	libs, _ := filepath.Glob(filepath.Join(adir, "app", "src", "main", "jniLibs", "*", "libwails.so"))
	if len(libs) == 0 {
		return errors.New("no libwails.so found in build/android/app/src/main/jniLibs: run compile first")
	}

	var taskName, artifactRel string
	variantTitle := *variant
	if variantTitle != "" {
		variantTitle = strings.ToUpper(variantTitle[:1]) + variantTitle[1:]
	}
	switch *kind {
	case "apk":
		taskName = "assemble" + variantTitle
		artifactRel = filepath.Join("app", "build", "outputs", "apk", *variant, fmt.Sprintf("app-%s.apk", *variant))
	case "aab":
		taskName = "bundle" + variantTitle
		artifactRel = filepath.Join("app", "build", "outputs", "bundle", *variant, fmt.Sprintf("app-%s.aab", *variant))
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "gradlew.bat", taskName)
	} else {
		cmd = exec.Command("sh", "./gradlew", taskName)
	}
	cmd.Dir = adir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = withToolEnv(os.Environ())
	fmt.Printf("Running Gradle %s...\n", taskName)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gradle %s failed: %w", taskName, err)
	}

	artifact := filepath.Join(adir, artifactRel)
	if !fileExists(artifact) {
		return fmt.Errorf("Gradle succeeded but the artifact was not found: %s", artifact)
	}
	outDir := *binDir
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(root, outDir)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	ext := "." + *kind
	dest := filepath.Join(outDir, *appName+ext)
	if err := copyFile(artifact, dest); err != nil {
		return err
	}
	info, _ := os.Stat(dest)
	fmt.Printf("%s created: %s (%d bytes)\n", strings.ToUpper(*kind), dest, info.Size())
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}

// ---------------------------------------------------------------------------
// adb / run-apk / logs
// ---------------------------------------------------------------------------

func adbPath(sdk string) string {
	exe := "adb"
	if runtime.GOOS == "windows" {
		exe = "adb.exe"
	}
	return filepath.Join(sdk, "platform-tools", exe)
}

func requireADB() (string, error) {
	sdk, err := requireSDK()
	if err != nil {
		return "", err
	}
	p := adbPath(sdk)
	if !fileExists(p) {
		if lp, err := exec.LookPath("adb"); err == nil {
			return lp, nil
		}
		return "", fmt.Errorf("adb not found at %s: install Android SDK platform-tools", p)
	}
	return p, nil
}

func cmdADB(args []string) error {
	adb, err := requireADB()
	if err != nil {
		return err
	}
	cmd := exec.Command(adb, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = withToolEnv(os.Environ())
	return cmd.Run()
}

type adbDevice struct {
	Serial string
	State  string
}

func adbDevices(adb string) ([]adbDevice, error) {
	out, err := exec.Command(adb, "devices").Output()
	if err != nil {
		return nil, err
	}
	var devices []adbDevice
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == "device" {
			devices = append(devices, adbDevice{Serial: fields[0], State: fields[1]})
		}
	}
	return devices, nil
}

func cmdRunAPK(args []string) error {
	fs := flag.NewFlagSet("run-apk", flag.ContinueOnError)
	apk := fs.String("apk", "", "path to the APK")
	appName := fs.String("app-name", "persona", "APK base name when -apk is empty")
	binDir := fs.String("bin-dir", "bin", "bin directory")
	appID := fs.String("app-id", "com.persona.app", "Android application ID")
	activity := fs.String("activity", "com.wails.app.MainActivity", "fully-qualified launcher activity")
	device := fs.String("device", "", "target device serial (defaults to DEVICE_ID or first matching device)")
	physical := fs.Bool("physical", false, "only use a physical (non-emulator) device")
	emulatorOnly := fs.Bool("emulator", false, "only use an emulator")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	adb, err := requireADB()
	if err != nil {
		return err
	}
	apkPath := *apk
	if apkPath == "" {
		apkPath = filepath.Join(root, *binDir, *appName+".apk")
	} else if !filepath.IsAbs(apkPath) {
		apkPath = filepath.Join(root, apkPath)
	}
	if !fileExists(apkPath) {
		return fmt.Errorf("APK not found: %s", apkPath)
	}

	serial := strings.TrimSpace(*device)
	if serial == "" {
		serial = strings.TrimSpace(os.Getenv("DEVICE_ID"))
	}
	if serial == "" {
		devices, err := adbDevices(adb)
		if err != nil {
			return fmt.Errorf("adb devices failed: %w", err)
		}
		var candidates []string
		for _, d := range devices {
			isEmu := strings.HasPrefix(d.Serial, "emulator-")
			if *physical && isEmu {
				continue
			}
			if *emulatorOnly && !isEmu {
				continue
			}
			candidates = append(candidates, d.Serial)
		}
		if len(candidates) == 0 {
			if *physical {
				return errors.New("no connected physical Android device found (pass DEVICE_ID=<serial> or connect a device)")
			}
			if *emulatorOnly {
				return errors.New("no running Android emulator found (run android:ensure-emulator first)")
			}
			return errors.New("no connected Android device or emulator found")
		}
		if len(candidates) > 1 && !*physical && !*emulatorOnly {
			// Prefer an emulator when several are attached.
			for _, c := range candidates {
				if strings.HasPrefix(c, "emulator-") {
					serial = c
					break
				}
			}
		}
		if serial == "" {
			serial = candidates[0]
		}
	}

	run := func(name string, a ...string) error {
		cmd := exec.Command(adb, append([]string{"-s", serial}, a...)...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		cmd.Env = withToolEnv(os.Environ())
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("adb %s failed: %w", name, err)
		}
		return nil
	}
	// Update in place so app data (database, settings, sync metadata) survives
	// reinstalling a debug/release build over an existing install.
	if err := run("install", "install", "-r", apkPath); err != nil {
		return err
	}
	if err := run("start", "shell", "am", "start", "-n", *appID+"/"+*activity); err != nil {
		return err
	}
	fmt.Printf("Launched %s/%s on %s\n", *appID, *activity, serial)
	return nil
}

func cmdLogs(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	pattern := fs.String("filter", `Wails|persona`, "regular expression to filter logcat lines")
	all := fs.Bool("all", false, "show all logcat lines")
	device := fs.String("device", "", "device serial")
	if err := fs.Parse(args); err != nil {
		return err
	}
	adb, err := requireADB()
	if err != nil {
		return err
	}
	var re *regexp.Regexp
	if !*all {
		re, err = regexp.Compile("(?i)" + *pattern)
		if err != nil {
			return fmt.Errorf("invalid filter: %w", err)
		}
	}
	adbArgs := []string{}
	serial := *device
	if serial == "" {
		serial = os.Getenv("DEVICE_ID")
	}
	if serial == "" {
		if devices, err := adbDevices(adb); err == nil && len(devices) > 0 {
			serial = devices[0].Serial
		}
	}
	if serial != "" {
		adbArgs = append(adbArgs, "-s", serial)
	}
	adbArgs = append(adbArgs, "logcat", "-v", "time")
	cmd := exec.Command(adb, adbArgs...)
	cmd.Env = withToolEnv(os.Environ())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if re == nil || re.MatchString(line) {
			fmt.Println(line)
		}
	}
	return cmd.Wait()
}

// ---------------------------------------------------------------------------
// emulator
// ---------------------------------------------------------------------------

func sdkBinary(sdk, rel, name string) string {
	if runtime.GOOS == "windows" {
		p := filepath.Join(sdk, rel, name+".exe")
		if fileExists(p) {
			return p
		}
		p = filepath.Join(sdk, rel, name+".bat")
		if fileExists(p) {
			return p
		}
	}
	p := filepath.Join(sdk, rel, name)
	if fileExists(p) {
		return p
	}
	return ""
}

func findAvdManager(sdk string) string {
	base := filepath.Join(sdk, "cmdline-tools")
	entries, err := os.ReadDir(base)
	if err == nil {
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Slice(names, func(i, j int) bool { return compareVersions(names[i], names[j]) > 0 })
		for _, n := range names {
			if p := sdkBinary(sdk, filepath.Join("cmdline-tools", n, "bin"), "avdmanager"); p != "" {
				return p
			}
		}
	}
	if lp, err := exec.LookPath("avdmanager"); err == nil {
		return lp
	}
	return ""
}

func runTool(path string, env []string, stdin string, args ...string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(path), ".bat") {
		// cmd.exe treats characters such as ';' in --package system-images;... as
		// argument separators unless every argument is quoted explicitly.
		quote := func(s string) string {
			return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
		}
		parts := []string{quote(path)}
		for _, a := range args {
			parts = append(parts, quote(a))
		}
		line := strings.Join(parts, " ")
		cmd = exec.Command("cmd.exe", "/d", "/s", "/c", `"`+line+`"`)
	} else {
		cmd = exec.Command(path, args...)
	}
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func cmdEnsureEmulator(args []string) error {
	fs := flag.NewFlagSet("ensure-emulator", flag.ContinueOnError)
	avdName := fs.String("avd", "persona", "AVD name to create when none exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	sdk, err := requireSDK()
	if err != nil {
		return err
	}
	adb, err := requireADB()
	if err != nil {
		return err
	}
	env := withToolEnv(os.Environ())

	waitBoot := func(serial string) error {
		deadline := time.Now().Add(150 * time.Second)
		for time.Now().Before(deadline) {
			out, _ := exec.Command(adb, "-s", serial, "shell", "getprop", "sys.boot_completed").Output()
			if strings.TrimSpace(string(out)) == "1" {
				return nil
			}
			time.Sleep(time.Second)
		}
		return fmt.Errorf("emulator %s did not finish booting in time", serial)
	}

	if devices, err := adbDevices(adb); err == nil {
		for _, d := range devices {
			if strings.HasPrefix(d.Serial, "emulator-") {
				fmt.Printf("Emulator already running: %s\n", d.Serial)
				return waitBoot(d.Serial)
			}
		}
	}

	emulator := sdkBinary(sdk, "emulator", "emulator")
	if emulator == "" {
		return fmt.Errorf("Android emulator not found under %s/emulator: install the Android SDK emulator package", sdk)
	}

	avd := ""
	{
		cmd := exec.Command(emulator, "-list-avds")
		cmd.Env = env
		out, err := cmd.Output()
		if err == nil {
			lines := []string{}
			for _, line := range strings.Split(string(out), "\n") {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "INFO") && !strings.HasPrefix(line, "WARNING") {
					lines = append(lines, line)
				}
			}
			if len(lines) > 0 {
				avd = lines[len(lines)-1]
			}
		}
	}

	if avd == "" {
		abi := "x86_64"
		if runtime.GOARCH == "arm64" {
			abi = "arm64-v8a"
		}
		imagesRoot := filepath.Join(sdk, "system-images")
		var packages []string
		entries, _ := os.ReadDir(imagesRoot)
		for _, apiDir := range entries {
			if !apiDir.IsDir() || !strings.HasPrefix(apiDir.Name(), "android-") {
				continue
			}
			tags, _ := os.ReadDir(filepath.Join(imagesRoot, apiDir.Name()))
			for _, tag := range tags {
				if !tag.IsDir() {
					continue
				}
				if isDir(filepath.Join(imagesRoot, apiDir.Name(), tag.Name(), abi)) {
					packages = append(packages, fmt.Sprintf("%s;%s;%s", apiDir.Name(), tag.Name(), abi))
				}
			}
		}
		if len(packages) == 0 {
			return fmt.Errorf("no Android system image installed for %s: install one, e.g. sdkmanager \"system-images;android-35;google_apis;%s\"", abi, abi)
		}
		sort.Slice(packages, func(i, j int) bool { return compareVersions(packages[i], packages[j]) < 0 })
		pkg := packages[len(packages)-1]
		avdmanager := findAvdManager(sdk)
		if avdmanager == "" {
			return errors.New("avdmanager not found: install Android SDK cmdline-tools")
		}
		fmt.Printf("Creating AVD %q from %s...\n", *avdName, pkg)
		out, err := runTool(avdmanager, env, "no\n", "create", "avd", "--name", *avdName, "--package", pkg, "--device", "pixel_7", "--force")
		if err != nil {
			return fmt.Errorf("avdmanager create failed: %w\n%s", err, out)
		}
		avd = *avdName
	}

	fmt.Printf("Starting emulator %s...\n", avd)
	cmd := exec.Command(emulator, "-avd", avd, "-no-snapshot-load")
	cmd.Env = env
	// Detach the emulator so it outlives this command.
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start emulator: %w", err)
	}
	_ = cmd.Process.Release()

	waitCtx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	waitCmd := exec.CommandContext(waitCtx, adb, "wait-for-device")
	waitCmd.Env = env
	if err := waitCmd.Run(); err != nil {
		return fmt.Errorf("emulator did not connect to adb: %w", err)
	}

	devices, _ := adbDevices(adb)
	for _, d := range devices {
		if strings.HasPrefix(d.Serial, "emulator-") {
			if err := waitBoot(d.Serial); err != nil {
				return err
			}
			fmt.Printf("Emulator booted: %s\n", d.Serial)
			return nil
		}
	}
	return errors.New("emulator started but no emulator device appeared in adb")
}

// ---------------------------------------------------------------------------
// check-deps
// ---------------------------------------------------------------------------

func cmdCheckDeps() error {
	fmt.Println("Checking Android development dependencies...")
	var missing []string
	ok := func(format string, a ...any) { fmt.Printf("✓ "+format+"\n", a...) }
	bad := func(msg string) {
		missing = append(missing, msg)
		fmt.Println("✗ " + msg)
	}

	if out, err := exec.Command("go", "version").Output(); err == nil {
		ok("%s", strings.TrimSpace(string(out)))
	} else {
		bad("Go is not installed or not on PATH (https://go.dev/dl/)")
	}
	sdk := findSDK()
	if sdk == "" {
		bad("Android SDK not found: install it and set ANDROID_HOME (or ANDROID_SDK_ROOT)")
	} else {
		ok("Android SDK: %s", sdk)
		if ndk, err := findNDK(sdk); err != nil {
			bad(err.Error())
		} else {
			ok("Android NDK: %s", ndk)
		}
		if fileExists(adbPath(sdk)) {
			ok("adb: %s", adbPath(sdk))
		} else if lp, err := exec.LookPath("adb"); err == nil {
			ok("adb: %s", lp)
		} else {
			bad("adb not found: install SDK platform-tools")
		}
		if emu := sdkBinary(sdk, "emulator", "emulator"); emu != "" {
			ok("Android emulator: %s", emu)
		} else {
			fmt.Println("⚠ Android emulator not found (optional; install the SDK emulator package)")
		}
		if findAvdManager(sdk) != "" {
			ok("avdmanager available")
		} else {
			fmt.Println("⚠ avdmanager not found (optional; install SDK cmdline-tools)")
		}
	}
	if jh := javaHome(); jh != "" {
		ok("JAVA_HOME: %s", jh)
	} else {
		bad("Java not found: install JDK 21 and set JAVA_HOME")
	}
	if len(missing) > 0 {
		fmt.Println("\nMissing dependencies:")
		for _, m := range missing {
			fmt.Println("  - " + m)
		}
		return errors.New("Android development dependencies are incomplete")
	}
	fmt.Println("\nAll required Android development dependencies are present.")
	return nil
}

// ---------------------------------------------------------------------------
// studio / clean
// ---------------------------------------------------------------------------

func cmdStudio(args []string) error {
	adir, err := androidDir()
	if err != nil {
		return err
	}
	var candidates []string
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		candidates = []string{
			filepath.Join(local, "Programs", "Android Studio", "bin", "studio64.exe"),
			`C:\Program Files\Android\Android Studio\bin\studio64.exe`,
		}
	case "darwin":
		candidates = []string{"/Applications/Android Studio.app"}
	default:
		candidates = []string{"/usr/bin/android-studio", filepath.Join(home, "android-studio", "bin", "studio")}
	}
	if lp, err := exec.LookPath("studio"); err == nil {
		candidates = append([]string{lp}, candidates...)
	}
	if runtime.GOOS == "windows" {
		if lp, err := exec.LookPath("studio64.exe"); err == nil {
			candidates = append([]string{lp}, candidates...)
		}
	}
	for _, c := range candidates {
		if !fileExists(c) && !isDir(c) {
			continue
		}
		var cmd *exec.Cmd
		if runtime.GOOS == "darwin" && strings.HasSuffix(c, ".app") {
			cmd = exec.Command("open", "-a", c, adir)
		} else {
			cmd = exec.Command(c, adir)
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		fmt.Println("Opened Android Studio")
		return nil
	}
	return errors.New("Android Studio not found: install it from https://developer.android.com/studio, then open build/android")
}

func cmdClean(args []string) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	adir := filepath.Join(root, "build", "android")
	targets := []string{
		filepath.Join(adir, "app", "build"),
		filepath.Join(adir, ".gradle"),
		filepath.Join(root, "bin", "persona.apk"),
		filepath.Join(root, "bin", "persona.aab"),
	}
	libs, _ := filepath.Glob(filepath.Join(adir, "app", "src", "main", "jniLibs", "*", "libwails.so"))
	targets = append(targets, libs...)
	for _, t := range targets {
		if err := os.RemoveAll(t); err != nil {
			return err
		}
		fmt.Println("Removed", t)
	}
	return nil
}
