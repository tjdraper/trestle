import AppKit
import CoreGraphics
import Foundation

// Draws every Trestle icon from one geometry: the Icon Composer layers in Apple/Trestle.icon,
// the Linux app's SVG and PNGs, and the one-color mark.
//
// Run from the repository root:
// swift Icons/GenerateIcons.swift

let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()

// The bridge: a deck across the canyon on posts, with girts at fixed heights and
// X bracing in every bay the canyon floor leaves room for.
let deckY: CGFloat = 400
let deckHeight: CGFloat = 60
let deckBottom = deckY + deckHeight
let posts: [CGFloat] = [128, 320, 512, 704, 896]
let girts: [CGFloat] = [640, 790]
let memberWidth: CGFloat = 38
// A bay shorter than this gets no bracing; its X would be a blot at small sizes.
let minimumBraceHeight: CGFloat = 70

let canyonRim = deckBottom + 40
let canyonFloor: CGFloat = 910
let canyonFloorHalfWidth: CGFloat = 130

// One car per session, in the colors the other apps' icons use.
let carWidth: CGFloat = 220
let carHeight: CGFloat = 126
let carGap: CGFloat = 8
let carRadius: CGFloat = 32
let carColors = ["rgb(240,112,32)", "rgb(61,200,114)", "rgb(74,144,217)"]

let skyLight = "rgb(52,120,196)"
let rockLight = "rgb(204,96,58)"
let skyDark = "rgb(14,30,58)"
let rockDark = "rgb(74,30,18)"

// Freedesktop icons carry their own shape; this matches the rounding of a Mac icon's corners.
let linuxCornerRadius: CGFloat = 225
// The glass's translucency, flattened.
let linuxBridgeOpacity = 0.9
let linuxPNGSizes = [16, 24, 32, 48, 64, 128, 256, 512]

func canyonGround(_ x: CGFloat) -> CGFloat {
    let distance = abs(x - 512)
    if distance <= canyonFloorHalfWidth { return canyonFloor }
    let slope = (canyonFloor - canyonRim) / (512 - canyonFloorHalfWidth)
    return max(canyonRim, canyonFloor - (distance - canyonFloorHalfWidth) * slope)
}

let canyon: CGPath = {
    let path = CGMutablePath()
    path.addLines(between: [
        CGPoint(x: 0, y: 1024), CGPoint(x: 0, y: canyonRim),
        CGPoint(x: 512 - canyonFloorHalfWidth, y: canyonFloor), CGPoint(x: 512 + canyonFloorHalfWidth, y: canyonFloor),
        CGPoint(x: 1024, y: canyonRim), CGPoint(x: 1024, y: 1024),
    ])
    path.closeSubpath()
    return path
}()

// Icon Composer shapes glass from the filled area of each path, so open strokes would gain
// phantom chords. The bridge is written as one filled outline.
let bridge: CGPath = {
    let members = CGMutablePath()
    func member(_ x0: CGFloat, _ y0: CGFloat, _ x1: CGFloat, _ y1: CGFloat) {
        members.move(to: CGPoint(x: x0, y: y0))
        members.addLine(to: CGPoint(x: x1, y: y1))
    }
    for x in posts { member(x, deckBottom, x, canyonGround(x)) }
    let storyTops = [deckBottom] + girts
    for (left, right) in zip(posts, posts.dropFirst()) {
        let floor = min(canyonGround(left), canyonGround(right))
        for (index, top) in storyTops.enumerated() {
            let bottom = min(index + 1 < storyTops.count ? storyTops[index + 1] : floor, floor)
            guard bottom - top > minimumBraceHeight else { continue }
            member(left, top, right, bottom)
            member(right, top, left, bottom)
            if index > 0 { member(left, top, right, top) }
        }
    }
    let lattice = members.copy(strokingWithWidth: memberWidth, lineCap: .round, lineJoin: .round, miterLimit: 10)
    // The deck runs past the edges so the system's icon mask, not the drawing, ends it.
    return lattice.union(CGPath(rect: CGRect(x: -20, y: deckY, width: 1064, height: deckHeight), transform: nil))
}()

let cars: [CGPath] = {
    let left = 512 - (3 * carWidth + 2 * carGap) / 2
    return (0..<3).map { index in
        let rect = CGRect(x: left + CGFloat(index) * (carWidth + carGap), y: deckY - 18 - carHeight,
                          width: carWidth, height: carHeight)
        return CGPath(roundedRect: rect, cornerWidth: carRadius, cornerHeight: carRadius, transform: nil)
    }
}()

func pathData(_ path: CGPath) -> String {
    func point(_ p: CGPoint) -> String { String(format: "%.2f %.2f", p.x, p.y) }
    var parts: [String] = []
    path.applyWithBlock { element in
        let points = element.pointee.points
        switch element.pointee.type {
        case .moveToPoint: parts.append("M\(point(points[0]))")
        case .addLineToPoint: parts.append("L\(point(points[0]))")
        case .addQuadCurveToPoint: parts.append("Q\(point(points[0])) \(point(points[1]))")
        case .addCurveToPoint: parts.append("C\(point(points[0])) \(point(points[1])) \(point(points[2]))")
        case .closeSubpath: parts.append("Z")
        @unknown default: break
        }
    }
    return parts.joined(separator: " ")
}

func shape(_ path: CGPath, _ color: String) -> String {
    "<path d=\"\(pathData(path))\" style=\"fill:\(color);fill-rule:evenodd;\"/>"
}

func iconComposerSVG(_ body: String) -> String {
    """
    <?xml version="1.0" encoding="UTF-8" standalone="no"?>
    <svg width="100%" height="100%" viewBox="0 0 1024 1024" version="1.1" xmlns="http://www.w3.org/2000/svg">
    \(body)
    </svg>

    """
}

func write(_ contents: String, _ relativePath: String) {
    let url = root.appendingPathComponent(relativePath)
    try! FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
    try! contents.write(to: url, atomically: true, encoding: .utf8)
    print("Wrote \(relativePath)")
}

func background(sky: String, rock: String) -> String {
    "<rect x=\"0\" y=\"0\" width=\"1024\" height=\"1024\" style=\"fill:\(sky);\"/>\n" + shape(canyon, rock)
}

let assets = "Apple/Trestle.icon/Assets"
write(iconComposerSVG(background(sky: skyLight, rock: rockLight)), "\(assets)/background-light.svg")
write(iconComposerSVG(background(sky: skyDark, rock: rockDark)), "\(assets)/background-dark.svg")
write(iconComposerSVG(zip(cars, carColors).map { shape($0, $1) }.joined(separator: "\n")), "\(assets)/cars.svg")
write(iconComposerSVG(shape(bridge, "rgb(255,255,255)")), "\(assets)/bridge.svg")

write("""
{
  "fill" : {
    "automatic-gradient" : "display-p3:0.45000,0.70000,0.95000,1.00000"
  },
  "groups" : [
    {
      "blur-material" : 1,
      "layers" : [
        {
          "image-name" : "cars.svg",
          "name" : "cars"
        }
      ],
      "name" : "cars",
      "shadow" : {
        "kind" : "neutral",
        "opacity" : 1
      },
      "specular" : true,
      "translucency" : {
        "enabled" : true,
        "value" : 0
      }
    },
    {
      "blur-material" : 1,
      "layers" : [
        {
          "glass" : true,
          "image-name" : "bridge.svg",
          "name" : "bridge"
        }
      ],
      "name" : "bridge",
      "shadow" : {
        "kind" : "neutral",
        "opacity" : 1
      },
      "translucency" : {
        "enabled" : true,
        "value" : 0.4
      }
    },
    {
      "blend-mode" : "normal",
      "blur-material" : null,
      "layers" : [
        {
          "glass" : true,
          "hidden" : false,
          "image-name" : "background-light.svg",
          "name" : "background-light",
          "opacity-specializations" : [
            {
              "appearance" : "dark",
              "value" : 0
            },
            {
              "appearance" : "tinted",
              "value" : 1
            }
          ]
        },
        {
          "image-name" : "background-dark.svg",
          "name" : "background-dark"
        }
      ],
      "lighting" : "individual",
      "name" : "background",
      "shadow" : {
        "kind" : "neutral",
        "opacity" : 0.5
      },
      "specular" : true,
      "translucency" : {
        "enabled" : false,
        "value" : 0.5
      }
    }
  ],
  "supported-platforms" : {
    "circles" : [
      "watchOS"
    ],
    "squares" : "shared"
  }
}

""", "Apple/Trestle.icon/icon.json")

// Qt's SVG renderer ignores clipPath, so every shape is cut to the rounded square itself.
let square = CGPath(roundedRect: CGRect(x: 0, y: 0, width: 1024, height: 1024),
                    cornerWidth: linuxCornerRadius, cornerHeight: linuxCornerRadius, transform: nil)
let linuxSVG = """
<?xml version="1.0" encoding="UTF-8"?>
<!-- Generated by Icons/GenerateIcons.swift; edit the script, not this file. -->
<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
  \(shape(square, skyLight))
  \(shape(canyon.intersection(square), rockLight))
  <g opacity="\(linuxBridgeOpacity)">\(shape(bridge.intersection(square), "rgb(255,255,255)"))</g>
  \(zip(cars, carColors).map { shape($0, $1) }.joined(separator: "\n  "))
</svg>

"""
write(linuxSVG, "Linux/packaging/trestle.svg")

// A template image takes its color from wherever it's shown, so the mark is one black shape.
// Its deck stops just past the outer posts; at full width the mark would shrink to a sliver
// in a square slot.
let markOverhang: CGFloat = 48
let markBounds = CGRect(x: posts.first! - markOverhang, y: 0,
                        width: posts.last! - posts.first! + 2 * markOverhang, height: 1024)
let mark = cars.reduce(bridge.intersection(CGPath(rect: markBounds, transform: nil))) {
    $0.union($1)
}
let markBox = mark.boundingBoxOfPath.integral
write("""
<?xml version="1.0" encoding="UTF-8"?>
<!-- Generated by Icons/GenerateIcons.swift; edit the script, not this file. -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="\(Int(markBox.minX)) \(Int(markBox.minY)) \(Int(markBox.width)) \(Int(markBox.height))">
  \(shape(mark, "#000"))
</svg>

""", "Icons/TrestleMark.svg")

guard let linuxImage = NSImage(data: Data(linuxSVG.utf8)) else { fatalError("Couldn't read the Linux SVG") }
for size in linuxPNGSizes {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8,
                                  samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
                                  bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    NSGraphicsContext.current?.imageInterpolation = .high
    linuxImage.draw(in: NSRect(x: 0, y: 0, width: size, height: size))
    NSGraphicsContext.restoreGraphicsState()
    let relativePath = "Linux/packaging/icons/\(size)x\(size)/trestle.png"
    let url = root.appendingPathComponent(relativePath)
    try! FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
    try! bitmap.representation(using: .png, properties: [:])!.write(to: url)
    print("Wrote \(relativePath)")
}
