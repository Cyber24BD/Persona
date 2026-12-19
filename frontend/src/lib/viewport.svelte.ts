// Shared responsive breakpoint used by the shell (desktop sidebar starts at 900px).
// Components that need structural mobile adaptations read this reactive flag.
const MOBILE_QUERY = "(max-width: 899px)";

let mobile = $state(false);

if (typeof window !== "undefined") {
  const mql = window.matchMedia(MOBILE_QUERY);
  mobile = mql.matches;
  mql.addEventListener("change", (e) => {
    mobile = e.matches;
  });
}

export function isMobileViewport(): boolean {
  return mobile;
}
