// Only public https:// URLs may be embedded or opened as external links from
// user-authored content. Loopback, private-network, single-label and
// credential-bearing URLs are rejected so content cannot probe local services
// or the built-in app origin.
export function parsePublicHttpsUrl(raw: string): URL | null {
  let parsed: URL;
  try {
    parsed = new URL(raw);
  } catch {
    return null;
  }
  if (parsed.protocol !== "https:") return null;
  if (parsed.username || parsed.password) return null;
  const host = parsed.hostname.toLowerCase();
  if (!host) return null;
  if (host === "localhost" || host.endsWith(".localhost") || host.endsWith(".local")) return null;
  if (!host.includes(".") && !host.includes(":")) return null;
  if (host.startsWith("[")) {
    if (isBlockedIpv6(host.slice(1, -1))) return null;
  } else if (isBlockedIpv4(host)) {
    return null;
  }
  return parsed;
}

function isBlockedIpv4(host: string): boolean {
  const match = host.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/);
  if (!match) return false;
  const parts = match.slice(1).map(Number);
  if (parts.some((n) => n > 255)) return true;
  const [a, b, c] = parts;
  return (
    a === 0 ||
    a === 10 ||
    a === 127 ||
    (a === 100 && b >= 64 && b <= 127) ||
    (a === 169 && b === 254) ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168) ||
    (a === 192 && b === 0 && (c === 0 || c === 2)) ||
    (a === 198 && (b === 18 || b === 19)) ||
    (a === 198 && b === 51 && c === 100) ||
    (a === 203 && b === 0 && c === 113) ||
    a >= 224
  );
}

function isBlockedIpv6(host: string): boolean {
  if (host === "::" || host === "::1") return true;
  const tail = host.slice(host.lastIndexOf(":") + 1);
  if (tail.includes(".") && isBlockedIpv4(tail)) return true;
  if (host.startsWith("::ffff:")) return true;
  const first = parseInt(host.split(":")[0] || "0", 16);
  if (Number.isNaN(first)) return true;
  if ((first & 0xfe00) === 0xfc00) return true; // unique local fc00::/7
  if ((first & 0xffc0) === 0xfe80) return true; // link local fe80::/10
  if ((first & 0xff00) === 0xff00) return true; // multicast
  return false;
}
