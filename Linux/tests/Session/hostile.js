// What a page tries that its policy, its guard, and the app each refuse.
window.seen = {};
fetch("https://example.com/").then(() => seen.fetch = "loaded", () => seen.fetch = "refused");
fetch("file:///etc/hostname").then(() => seen.file = "loaded", () => seen.file = "refused");
for (const [name, address] of [["image", "https://example.com/a.png"], ["data", "data:image/png;base64,AAAA"]]) {
    const image = new Image();
    image.onload = () => seen[name] = "loaded";
    image.onerror = () => seen[name] = "refused";
    image.src = address;
}
const inline = document.createElement("script");
inline.textContent = "window.seen.inline = 'ran'";
document.head.append(inline);
try { eval("window.seen.eval = 'ran'"); } catch { seen.eval = "refused"; }
location.href = "https://example.com/elsewhere";
