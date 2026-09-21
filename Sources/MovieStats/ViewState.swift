import MovieStatsCore
import SwiftUI

/// Drop-in for `@State`. The macOS 27 SDK redeclares `@State` as a macro whose
/// plugin ships only inside Xcode, so the bare Command Line Tools can't build
/// it. `State<Value>` itself is still in the SDK; this wraps one and lets
/// ordinary property-wrapper synthesis supply `$binding`.
@propertyWrapper
struct ViewState<Value>: DynamicProperty {
    private var storage: State<Value>
    init(wrappedValue: Value) { storage = State(initialValue: wrappedValue) }
    init(initialValue: Value) { storage = State(initialValue: initialValue) }
    var wrappedValue: Value {
        get { storage.wrappedValue }
        nonmutating set { storage.wrappedValue = newValue }
    }
    var projectedValue: Binding<Value> { storage.projectedValue }
}
