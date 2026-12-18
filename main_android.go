//go:build android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Android is a c-shared library: main() is not called by the Go runtime on its
// own. Register it so Wails' JNI entry point starts the shared app runtime.
// Keeping this file in the root package (rather than generating a build
// overlay) makes Android builds portable across machines and operating systems.
func init() {
	application.RegisterAndroidMain(main)
}
