import Foundation

// Emits the MovieStats app icon as an Icon Composer bundle (`AppIcon.icon`):
// an `icon.json` composition plus SVG layers under `Assets/`. The system
// renders it as a layered Liquid Glass icon on macOS 26+ / iOS 26+ (light,
// dark, clear and tinted variants come for free) and `actool` flattens it
// for older releases — see make-icon.sh.
//
// Design: a film reel sitting on a strip of film, both white glass over a
// crimson gradient that fills the whole squircle. Artwork is pure flat
// shape with no shadows, gloss or gradients of its own — depth, highlights
// and translucency are the renderer's job, and baked-in effects fight it.
//
// Usage: icon-generator <output.icon>
// Coordinates are SVG (origin top-left, y down) on a 1024×1024 canvas.

let canvas: Double = 1024

guard let outputPath = CommandLine.arguments.dropFirst().first(where: { !$0.hasPrefix("--") }) else {
    FileHandle.standardError.write(Data("usage: icon-generator <output.icon>\n".utf8))
    exit(2)
}

func f(_ v: Double) -> String { String(format: "%.2f", v) }

// MARK: - Path builders (all even-odd so cut-outs show the layer beneath)

func circle(_ cx: Double, _ cy: Double, _ r: Double) -> String {
    "M\(f(cx - r)),\(f(cy)) a\(f(r)),\(f(r)) 0 1,0 \(f(2 * r)),0 a\(f(r)),\(f(r)) 0 1,0 \(f(-2 * r)),0 Z "
}

func roundedRect(_ x: Double, _ y: Double, _ w: Double, _ h: Double, _ r: Double) -> String {
    "M\(f(x + r)),\(f(y)) h\(f(w - 2 * r)) a\(f(r)),\(f(r)) 0 0,1 \(f(r)),\(f(r)) v\(f(h - 2 * r)) "
        + "a\(f(r)),\(f(r)) 0 0,1 \(f(-r)),\(f(r)) h\(f(-(w - 2 * r))) a\(f(r)),\(f(r)) 0 0,1 \(f(-r)),\(f(-r)) "
        + "v\(f(-(h - 2 * r))) a\(f(r)),\(f(r)) 0 0,1 \(f(r)),\(f(-r)) Z "
}

func svg(_ body: String) -> String {
    """
    <svg xmlns="http://www.w3.org/2000/svg" width="\(Int(canvas))" height="\(Int(canvas))" viewBox="0 0 \(Int(canvas)) \(Int(canvas))">
    \(body)
    </svg>

    """
}

// MARK: - Reel

let reelCenter = (x: 512.0, y: 448.0)
let reelRadius = 284.0

func reelLayer() -> String {
    var d = circle(reelCenter.x, reelCenter.y, reelRadius)
    let holeDistance = reelRadius * 0.58
    let holeRadius = reelRadius * 0.235
    for i in 0..<6 {
        let a = Double(i) / 6 * 2 * .pi + .pi / 6
        d += circle(reelCenter.x + holeDistance * cos(a), reelCenter.y + holeDistance * sin(a), holeRadius)
    }
    d += circle(reelCenter.x, reelCenter.y, reelRadius * 0.17) // hub cut-out
    d += circle(reelCenter.x, reelCenter.y, reelRadius * 0.07) // centre pin (re-filled by even-odd)
    return svg(#"<path fill="white" fill-rule="evenodd" d="\#(d)"/>"#)
}

// MARK: - Film strip

// A long strip rotated through the reel so a run of frames shows on each
// side. Length and angle are chosen so every corner stays inside the icon
// mask (≈225 px corner radius) rather than being clipped by it.
func filmLayer() -> String {
    let center = (x: 552.0, y: 612.0)
    let length = 900.0, height = 184.0, angle = -28.0
    let x0 = center.x - length / 2, y0 = center.y - height / 2

    var d = roundedRect(x0, y0, length, height, 26)

    let sprocketWidth = 26.0, sprocketHeight = 18.0, sprocketPitch = 46.0, sprocketInset = 13.0
    var sx = x0 + 28
    while sx + sprocketWidth <= x0 + length - 28 {
        d += roundedRect(sx, y0 + sprocketInset, sprocketWidth, sprocketHeight, 5)
        d += roundedRect(sx, y0 + height - sprocketInset - sprocketHeight, sprocketWidth, sprocketHeight, 5)
        sx += sprocketPitch
    }

    let frameTop = y0 + sprocketInset + sprocketHeight + 14
    let frameHeight = height - 2 * (sprocketInset + sprocketHeight + 14)
    let frameWidth = 124.0, divider = 18.0
    let frameCount = Int((length - divider) / (frameWidth + divider))
    let span = Double(frameCount) * frameWidth + Double(frameCount - 1) * divider
    var fx = x0 + (length - span) / 2
    for _ in 0..<frameCount {
        d += roundedRect(fx, frameTop, frameWidth, frameHeight, 10)
        fx += frameWidth + divider
    }

    return svg(#"<g transform="rotate(\#(f(angle)) \#(f(center.x)) \#(f(center.y)))"><path fill="white" fill-rule="evenodd" d="\#(d)"/></g>"#)
}

// MARK: - Composition

let iconJSON = """
{
  "fill" : {
    "automatic-gradient" : "srgb:0.83000,0.13000,0.24000,1.00000"
  },
  "groups" : [
    {
      "name" : "Reel",
      "layers" : [
        {
          "name" : "Reel",
          "image-name" : "Reel.svg",
          "glass" : true
        }
      ],
      "lighting" : "individual",
      "specular" : true,
      "blur-material" : 0.5,
      "shadow" : {
        "kind" : "neutral",
        "opacity" : 0.5
      },
      "translucency" : {
        "enabled" : true,
        "value" : 0.4
      }
    },
    {
      "name" : "Film",
      "layers" : [
        {
          "name" : "Film",
          "image-name" : "Film.svg",
          "glass" : true,
          "opacity" : 0.9
        }
      ],
      "lighting" : "individual",
      "specular" : true,
      "blur-material" : 0.5,
      "shadow" : {
        "kind" : "neutral",
        "opacity" : 0.45
      },
      "translucency" : {
        "enabled" : true,
        "value" : 0.55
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

"""

// MARK: - Write the bundle

let bundle = URL(fileURLWithPath: outputPath)
let assets = bundle.appendingPathComponent("Assets")
let fm = FileManager.default
try? fm.removeItem(at: bundle)
try fm.createDirectory(at: assets, withIntermediateDirectories: true)
try iconJSON.write(to: bundle.appendingPathComponent("icon.json"), atomically: true, encoding: .utf8)
try reelLayer().write(to: assets.appendingPathComponent("Reel.svg"), atomically: true, encoding: .utf8)
try filmLayer().write(to: assets.appendingPathComponent("Film.svg"), atomically: true, encoding: .utf8)
print("wrote \(outputPath)")
