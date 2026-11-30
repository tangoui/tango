// Regenerates zh.tiff and en.tiff: 16 pt input-menu icons in the style of
// the system's own (a filled rounded square with the glyph knocked out),
// with 1x and 2x representations. Run from this directory:
//
//	swift gen.swift
import AppKit

func tile(_ glyph: String, scale: CGFloat) -> NSBitmapImageRep {
	let px = Int(16 * scale)
	let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px,
		bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
		colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
	rep.size = NSSize(width: 16, height: 16)
	NSGraphicsContext.saveGraphicsState()
	NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
	let rect = NSRect(x: 0.5, y: 0.5, width: 15, height: 15)
	NSColor.black.setFill()
	NSBezierPath(roundedRect: rect, xRadius: 3.5, yRadius: 3.5).fill()
	let font = NSFont.systemFont(ofSize: 11.5, weight: .semibold)
	let text = NSAttributedString(string: glyph, attributes: [.font: font, .foregroundColor: NSColor.black])
	let size = text.size()
	NSGraphicsContext.current!.compositingOperation = .destinationOut
	text.draw(at: NSPoint(x: (16 - size.width) / 2, y: (16 - size.height) / 2 + 0.25))
	NSGraphicsContext.restoreGraphicsState()
	return rep
}

for (name, glyph) in [("zh", "中"), ("en", "英")] {
	let reps = [tile(glyph, scale: 1), tile(glyph, scale: 2)]
	let data = NSBitmapImageRep.tiffRepresentationOfImageReps(in: reps, using: .lzw, factor: 0)!
	try! data.write(to: URL(fileURLWithPath: "\(name).tiff"))
}
