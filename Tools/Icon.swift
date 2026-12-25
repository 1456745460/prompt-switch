import AppKit

func drawIcon(_ size: Int) -> Data {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    defer { NSGraphicsContext.restoreGraphicsState() }
    let graphics = NSGraphicsContext(bitmapImageRep: bitmap)!
    NSGraphicsContext.current = graphics
    let ctx = graphics.cgContext
    ctx.scaleBy(x: CGFloat(size)/1024, y: CGFloat(size)/1024)
    let tile = NSBezierPath(roundedRect: NSRect(x: 92,y: 92,width: 840,height: 840), xRadius: 191, yRadius: 191)
    ctx.saveGState()
    ctx.setShadow(offset: CGSize(width: 0,height: -13), blur: 30, color: NSColor.black.withAlphaComponent(0.26).cgColor)
    NSColor.white.setFill()
    tile.fill()
    ctx.restoreGState()
    NSGradient(starting: NSColor(srgbRed: 0.91,green: 0.24,blue: 0.14,alpha: 1), ending: NSColor(srgbRed: 1,green: 0.58,blue: 0.29,alpha: 1))!.draw(in: tile, angle: 75)
    let ivory = NSColor(srgbRed: 1,green: 0.98,blue: 0.92,alpha: 1)
    ctx.saveGState()
    ctx.setShadow(offset: CGSize(width: 0,height: -9), blur: 17, color: NSColor.black.withAlphaComponent(0.16).cgColor)
    ivory.setFill()
    NSBezierPath(roundedRect: NSRect(x: 213,y: 338,width: 598,height: 348), xRadius: 174,yRadius: 174).fill()
    ctx.restoreGState()
    NSColor(srgbRed: 0.14,green: 0.21,blue: 0.25,alpha: 1).setFill()
    NSBezierPath(ovalIn: NSRect(x: 500,y: 375,width: 274,height: 274)).fill()
    let chevron = NSBezierPath()
    chevron.move(to: NSPoint(x: 607,y: 572))
    chevron.line(to: NSPoint(x: 673,y: 512))
    chevron.line(to: NSPoint(x: 607,y: 452))
    chevron.lineWidth = 38
    chevron.lineCapStyle = .round
    chevron.lineJoinStyle = .round
    ivory.setStroke()
    chevron.stroke()
    graphics.flushGraphics()
    return bitmap.representation(using: .png, properties: [:])!
}
for points in [16,32,128,256,512] {
    for scale in [1,2] {
        let path = ".build/AppIcon.iconset/icon_\(points)x\(points)" + (scale == 1 ? "" : "@2x") + ".png"
        try drawIcon(points*scale).write(to: URL(fileURLWithPath: path))
    }
}
