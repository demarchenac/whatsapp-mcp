const trackingKeys = new Set([
	"fbclid",
	"gclid",
	"dclid",
	"igsh",
	"igshid",
	"mc_cid",
	"mc_eid",
]);

/** An optional identity policy. The original request is never rewritten or fetched. */
export function canonicalUrl(value: string): string {
	const url = new URL(value);
	if (
		!["https:", "http:"].includes(url.protocol) ||
		url.username ||
		url.password
	)
		throw new Error("Expected an HTTP(S) URL without credentials");
	for (const key of [...url.searchParams.keys()]) {
		if (
			key.toLowerCase().startsWith("utm_") ||
			trackingKeys.has(key.toLowerCase())
		)
			url.searchParams.delete(key);
	}
	if (
		["youtu.be", "youtube.com", "www.youtube.com", "m.youtube.com"].includes(
			url.hostname,
		)
	) {
		let video = url.searchParams.get("v");
		if (url.hostname === "youtu.be") video = url.pathname.split("/")[1] ?? null;
		if (/^\/(shorts|embed|live)\//.test(url.pathname))
			video = url.pathname.split("/")[2] ?? null;
		if (video && /^[A-Za-z0-9_-]{11}$/.test(video))
			return `https://www.youtube.com/watch?v=${video}`;
	}
	if (
		["instagram.com", "www.instagram.com", "m.instagram.com"].includes(
			url.hostname,
		)
	) {
		url.hostname = "www.instagram.com";
		url.pathname = `${url.pathname.replace(/\/+$/, "")}/`;
		if (/^\/(reel|reels|p|tv)\/[A-Za-z0-9_-]+\/$/.test(url.pathname)) {
			url.pathname = url.pathname.replace("/reels/", "/reel/");
			url.search = "";
		}
	}
	url.searchParams.sort();
	if (!url.hash.startsWith("#/") && !url.hash.startsWith("#!")) url.hash = "";
	return url.toString();
}
