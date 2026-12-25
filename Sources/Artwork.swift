import SwiftUI

extension Color {
    static let coral = Color(red: 0.88, green: 0.30, blue: 0.18)
    static let pine = Color(red: 0.10, green: 0.53, blue: 0.41)
    static let line = Color.primary.opacity(0.105)
}

// A static landscape between state changes. No display link or repeating timer.
struct Landscape: View, Animatable {
    var daylight: Double
    @Environment(\.colorScheme) private var scheme
    var animatableData: Double {
        get { daylight }
        set { daylight = newValue }
    }
    var body: some View {
        Canvas { context, size in
            let dark = scheme == .dark
            let scale = size.height / 136
            let width = size.width / scale
            context.scaleBy(x: scale, y: scale)
            context.translateBy(x: width - 460, y: 0)
            let sky = Color(red: 1, green: 0.94, blue: 0.87)
            let dusk = Color(red: 0.19, green: 0.20, blue: 0.25)
            let base = dark ? dusk : sky
            let bounds = CGRect(x: 460-width, y: 0, width: width, height: 136)
            context.fill(Path(bounds), with: .color(base))
            context.fill(Path(bounds), with: .linearGradient(Gradient(colors: [base, Color.orange.opacity(0.21)]), startPoint: CGPoint(x: 35,y: 0), endPoint: CGPoint(x: 420,y: 84)))
            let sun = CGPoint(x: 292 + 24 * daylight, y: 62 - 25 * daylight)
            for radius in [68.0, 49, 31] {
                let disc = CGRect(x: sun.x-radius, y: sun.y-radius, width: 2*radius, height: 2*radius)
                let fill = radius == 31 ? Color(red: 1, green: 0.47, blue: 0.25) : Color.white.opacity(0.16)
                context.fill(Path(ellipseIn: disc), with: .color(fill))
            }
            for (x,y,w) in [(210.0,44.0,54.0), (240,49,39), (354,32,68), (331,37,33)] {
                context.fill(Path(roundedRect: CGRect(x: x,y: y,width: w,height: 2), cornerRadius: 1), with: .color(.white.opacity(0.64)))
            }
            func ridge(_ points: [(Double,Double)], _ color: Color) {
                var path = Path()
                path.move(to: CGPoint(x: points[0].0,y: 138))
                for (x,y) in points { path.addLine(to: CGPoint(x: x,y: y)) }
                path.addLine(to: CGPoint(x: 462,y: 138))
                path.closeSubpath()
                context.fill(path, with: .color(color))
            }
            ridge([(0,136),(126,88),(153,94),(194,72),(209,75),(244,59),(286,83),(324,59),(348,65),(389,42),(421,53),(462,27)], Color(red: 0.95, green: 0.59, blue: 0.4))
            ridge([(0,136),(107,94),(126,97),(154,89),(171,93),(199,86),(213,90),(235,82),(278,93),(308,87),(339,67),(355,69),(405,48),(462,66)], Color(red: 0.86, green: 0.41, blue: 0.27))
            ridge([(70,136),(175,115),(223,89),(237,89),(265,100),(295,105),(350,86),(376,80),(402,65),(426,64),(462,46)], Color(red: 0.56, green: 0.31, blue: 0.29))
            let ink = Color(red: 0.16, green: 0.22, blue: 0.27)
            let teal = Color(red: 0.22, green: 0.32, blue: 0.34)
            ridge([(0,136),(132,121),(167,101),(203,107),(231,117),(282,126),(320,110),(359,104),(405,75),(462,70)], teal)
            func tree(_ x: Double,_ y: Double,_ h: Double,_ color: Color) {
                var path = Path()
                for level in 0...2 {
                    let top = y - h + h*0.2*Double(level)
                    let span = h*(0.095 + Double(level)*0.036)
                    path.move(to: CGPoint(x: x,y: top))
                    path.addLine(to: CGPoint(x: x-span,y: top+h*0.48))
                    path.addLine(to: CGPoint(x: x+span,y: top+h*0.48))
                    path.closeSubpath()
                }
                path.addRect(CGRect(x: x-h*0.018,y: y-h*0.2,width: h*0.036,height: h*0.23))
                context.fill(path, with: .color(color))
            }
            for i in 0..<32 {
                let x = 315 + Double(i)*5
                tree(x, max(72, 123-(x-315)*0.58), Double(10+(i*19)%22), teal)
            }
            ridge([(106,136),(163,123),(219,127),(281,132),(351,116),(391,96),(415,98),(462,77)], ink)
            for (x,y,h) in [(344.0,120.0,33.0),(369,113,51),(387,102,25),(403,101,53),(427,96,76),(447,91,43),(458,90,63),(176,128,40),(157,131,23),(196,132,31)] { tree(x,y,h,ink) }
            for (x,y,r) in [(168.0,40.0,6.0),(188,27,8),(203,33,4)] {
                var bird = Path()
                let px = x + daylight*21
                bird.move(to: CGPoint(x: px-r, y: y-3))
                bird.addQuadCurve(to: CGPoint(x: px, y: y), control: CGPoint(x: px-2, y: y-3))
                bird.addQuadCurve(to: CGPoint(x: px+r, y: y-4), control: CGPoint(x: px+2, y: y-4))
                context.stroke(bird, with: .color(dark ? .white : ink), lineWidth: 1.4)
            }
            context.fill(Path(bounds), with: .linearGradient(Gradient(colors: [base, base.opacity(0)]), startPoint: CGPoint(x: 10,y: 0), endPoint: CGPoint(x: 224,y: 0)))
        }.accessibilityHidden(true)
    }
}
