// The types both the transcript and Quick Look draw. Anything else is never handed to the engine's
// image decoder.
const drawableTypes = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

function decodeBase64(data: string): Uint8Array<ArrayBuffer> | undefined {
    try {
        const binary = atob(data);
        const bytes = new Uint8Array(binary.length);
        for (let index = 0; index < binary.length; index++) {
            bytes[index] = binary.charCodeAt(index);
        }
        return bytes;
    } catch {
        return undefined;
    }
}

// A blob: URL for image bytes in base64, the only kind of image the content security policy allows.
// None for a type that isn't drawn, or data that isn't base64.
export function imageURL(data: string, mimeType: string): string | undefined {
    const type = mimeType === "image/jpg" ? "image/jpeg" : mimeType;
    if (!drawableTypes.has(type)) {
        return undefined;
    }
    const bytes = decodeBase64(data);
    return bytes ? URL.createObjectURL(new Blob([bytes], { type })) : undefined;
}
