// Regenerates ../icon.png, the example's 1024×1024 application icon (used
// for the Windows language list and as the macOS fallback menu icon).
// Run from this directory: swift gen-app.swift
import AppKit

let px = 1024
let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px, bitsPerSample: 8,
	samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.saveGraphicsState()
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
NSColor(srgbRed: 0.086, green: 0.467, blue: 1.0, alpha: 1).setFill() // antd colorPrimary #1677ff
NSBezierPath(rect: NSRect(x: 0, y: 0, width: px, height: px)).fill()
let font = NSFont.systemFont(ofSize: 640, weight: .semibold)
let text = NSAttributedString(string: "拼", attributes: [.font: font, .foregroundColor: NSColor.white])
let size = text.size()
text.draw(at: NSPoint(x: (CGFloat(px) - size.width) / 2, y: (CGFloat(px) - size.height) / 2))
NSGraphicsContext.restoreGraphicsState()
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "../icon.png"))
