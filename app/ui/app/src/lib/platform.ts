// Returns true for platforms that use a native window frame (title bar owned by
// the OS) and no macOS-only integrations. That is Windows and Linux; only macOS
// reserves space for traffic lights and shows the extra desktop-app integrations.
export function isWindowsPlatform(): boolean {
  if (typeof window !== "undefined" && window.OLLAMA_PLATFORM) {
    return (
      window.OLLAMA_PLATFORM === "windows" || window.OLLAMA_PLATFORM === "linux"
    );
  }

  return (
    typeof navigator !== "undefined" &&
    navigator.platform.toLowerCase().includes("win")
  );
}

// Linux packages are updated by the distribution, so the app never offers updates.
export function isLinuxPlatform(): boolean {
  if (typeof window !== "undefined" && window.OLLAMA_PLATFORM) {
    return window.OLLAMA_PLATFORM === "linux";
  }

  return false;
}
