import AppKit
import Foundation

let size = 1024
let rect = CGRect(x: 0, y: 0, width: size, height: size)
let image = NSImage(size: NSSize(width: size, height: size))

func color(_ hex: UInt32, _ alpha: CGFloat = 1) -> NSColor {
    let red = CGFloat((hex >> 16) & 0xff) / 255
    let green = CGFloat((hex >> 8) & 0xff) / 255
    let blue = CGFloat(hex & 0xff) / 255
    return NSColor(calibratedRed: red, green: green, blue: blue, alpha: alpha)
}

func rounded(_ rect: CGRect, _ radius: CGFloat) -> NSBezierPath {
    NSBezierPath(roundedRect: rect, xRadius: radius, yRadius: radius)
}

image.lockFocus()
NSGraphicsContext.current?.imageInterpolation = .high

NSColor.clear.setFill()
rect.fill()

let bg = rounded(rect.insetBy(dx: 78, dy: 78), 210)
NSGraphicsContext.saveGraphicsState()
let shadow = NSShadow()
shadow.shadowColor = color(0x0b1320, 0.24)
shadow.shadowOffset = NSSize(width: 0, height: -18)
shadow.shadowBlurRadius = 38
shadow.set()
color(0x1f6f78).setFill()
bg.fill()
NSGraphicsContext.restoreGraphicsState()

let gradient = NSGradient(colors: [
    color(0x2f8b85),
    color(0x1f6f78),
    color(0x243b63),
])!
gradient.draw(in: bg, angle: -38)

let inner = rounded(rect.insetBy(dx: 128, dy: 128), 150)
color(0xffffff, 0.13).setStroke()
inner.lineWidth = 10
inner.stroke()

for i in 0..<7 {
    let y = CGFloat(258 + i * 70)
    let line = NSBezierPath()
    line.move(to: NSPoint(x: 220, y: y))
    line.line(to: NSPoint(x: 804, y: y))
    color(0xffffff, i % 2 == 0 ? 0.10 : 0.055).setStroke()
    line.lineWidth = 6
    line.stroke()
}

for x in [280, 512, 744] {
    let path = NSBezierPath()
    path.move(to: NSPoint(x: CGFloat(x), y: 282))
    path.line(to: NSPoint(x: CGFloat(x), y: 742))
    color(0xffffff, 0.08).setStroke()
    path.lineWidth = 5
    path.stroke()
}

let nodeCenters = [
    NSPoint(x: 300, y: 306),
    NSPoint(x: 724, y: 376),
    NSPoint(x: 362, y: 642),
    NSPoint(x: 684, y: 712),
]
for point in nodeCenters {
    let node = rounded(CGRect(x: point.x - 28, y: point.y - 28, width: 56, height: 56), 18)
    color(0xf8fafc, 0.9).setFill()
    node.fill()
    color(0x8ff3d2, 0.95).setStroke()
    node.lineWidth = 7
    node.stroke()
}

let badgeRect = CGRect(x: 254, y: 386, width: 516, height: 278)
let badge = rounded(badgeRect, 74)
NSGraphicsContext.saveGraphicsState()
let badgeShadow = NSShadow()
badgeShadow.shadowColor = color(0x111827, 0.28)
badgeShadow.shadowOffset = NSSize(width: 0, height: -10)
badgeShadow.shadowBlurRadius = 26
badgeShadow.set()
color(0xffffff, 0.95).setFill()
badge.fill()
NSGraphicsContext.restoreGraphicsState()

color(0x102a43).setStroke()
badge.lineWidth = 6
badge.stroke()

let title = "PHP"
let titleAttrs: [NSAttributedString.Key: Any] = [
    .font: NSFont.systemFont(ofSize: 160, weight: .black),
    .foregroundColor: color(0x102a43),
    .kern: 0,
]
let titleSize = title.size(withAttributes: titleAttrs)
title.draw(
    at: NSPoint(x: badgeRect.midX - titleSize.width / 2, y: badgeRect.midY - titleSize.height / 2 + 12),
    withAttributes: titleAttrs
)

let sub = "8000"
let subAttrs: [NSAttributedString.Key: Any] = [
    .font: NSFont.monospacedDigitSystemFont(ofSize: 52, weight: .semibold),
    .foregroundColor: color(0x1f6f78),
    .kern: 0,
]
let subSize = sub.size(withAttributes: subAttrs)
sub.draw(
    at: NSPoint(x: badgeRect.midX - subSize.width / 2, y: badgeRect.minY + 34),
    withAttributes: subAttrs
)

image.unlockFocus()

guard
    let tiff = image.tiffRepresentation,
    let bitmap = NSBitmapImageRep(data: tiff),
    let png = bitmap.representation(using: .png, properties: [:])
else {
    fatalError("Unable to render icon")
}

let output = CommandLine.arguments.dropFirst().first ?? "build/appicon.png"
try png.write(to: URL(fileURLWithPath: output))
