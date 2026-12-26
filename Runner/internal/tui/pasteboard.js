ObjC.import("AppKit");

// Prints a line of JSON naming the files copied, or the extension of the image, whose bytes follow.
function run() {
	const board = $.NSPasteboard.generalPasteboard;
	const output = $.NSFileHandle.fileHandleWithStandardOutput;
	const say = (found) => output.writeData($(JSON.stringify(found) + "\n").dataUsingEncoding($.NSUTF8StringEncoding));

	const files = [];
	const items = board.pasteboardItems;
	for (let i = 0; !items.isNil() && i < items.count; i++) {
		const address = items.objectAtIndex(i).stringForType("public.file-url");
		if (!address.isNil()) files.push($.NSURL.URLWithString(address).path.js);
	}
	if (files.length > 0) {
		say({ files });
		return;
	}
	const kinds = { "public.png": ".png", "public.jpeg": ".jpg", "org.webmproject.webp": ".webp", "com.compuserve.gif": ".gif" };
	for (const kind in kinds) {
		const image = board.dataForType(kind);
		if (!image.isNil()) {
			say({ image: kinds[kind] });
			output.writeData(image);
			return;
		}
	}
	// What macOS's own screenshots and many apps copy, which a prompt can't hold.
	const tiff = board.dataForType("public.tiff");
	if (!tiff.isNil()) {
		const png = $.NSBitmapImageRep.imageRepWithData(tiff).representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $());
		if (!png.isNil()) {
			say({ image: ".png" });
			output.writeData(png);
			return;
		}
	}
	say({});
}
