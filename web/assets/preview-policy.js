// These policies apply only inside the editor. Keep authored and exported HTML intact.
export function previewDocument(source, remote = localStorage.getItem("ide8flow-remote-assets") === "true") {
  const assets = "'self' data:" + (remote ? " https:" : "");
  const policy = "default-src 'none'; script-src 'none'; connect-src 'none'; form-action 'none'; base-uri 'none'; " +
    "style-src 'self' 'unsafe-inline'" + (remote ? " https:" : "") + "; " +
    "img-src " + assets + "; font-src " + assets + "; media-src " + assets;
  const meta = '<meta http-equiv="Content-Security-Policy" content="' + policy + '"><meta name="referrer" content="no-referrer">';
  // Place the policy before resources, including in pages with an implied head.
  const prefix = source.match(/^\s*(?:<!doctype[^>]*>\s*)?(?:<html\b[^>]*>\s*)?(?:<head\b[^>]*>)?/i)[0];
  return prefix + meta + source.slice(prefix.length);
}

export function usesRemoteAssets(source) {
  return /(?:\b(?:src|href|poster)\s*=|url\s*\(|@import)\s*["']?https:\/\//i.test(source ?? "");
}
