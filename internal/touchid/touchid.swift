// Touch ID for macOS, linked into the app by scripts/package-mac.sh. Go calls
// opslocker_touch with a command:
//
//   status   can this Mac use Touch ID?
//   create   make a key in the Secure Enclave that needs a fingerprint
//   agree    wait for a fingerprint, then do a key agreement with that key
//   move     the place for the fingerprint sign in the window has changed
//   cancel   stop waiting in the window
//
// It reads and writes JSON. Private keys never leave the Secure Enclave: "key"
// is an encrypted reference that only this Mac's chip can open.

import AppKit
import CryptoKit
import LocalAuthentication
import LocalAuthenticationEmbeddedUI
import Security

struct Spot: Decodable {
    let x: Double // the middle of the sign, in points from the window's top left
    let y: Double
}

struct Request: Decodable {
    let key: Data
    let peer: Data
    let spot: Spot? // without it, macOS shows its own box
}

struct Reply: Encodable {
    var key: Data?
    var publicKey: Data?
    var secret: Data?
    var error: String?
    var detail: String?
}

struct Failure: Error {
    let code: String
    var cause: Error?
    init(_ code: String, _ cause: Error? = nil) { self.code = code; self.cause = cause }
}

let biometrics = LAPolicy.deviceOwnerAuthenticationWithBiometrics

func requireTouchID(_ context: LAContext) throws {
    var problem: NSError?
    if !SecureEnclave.isAvailable || !context.canEvaluatePolicy(biometrics, error: &problem) {
        throw Failure("unavailable", problem)
    }
}

func screenIsLocked() -> Bool {
    let session = CGSessionCopyCurrentDictionary() as? [String: Any]
    return session?["CGSSessionScreenIsLocked"] as? Bool ?? false
}

func create() throws -> Reply {
    try requireTouchID(LAContext())
    var problem: Unmanaged<CFError>?
    // biometryCurrentSet: the key stops working when a fingerprint is added or
    // removed, so nobody can add their own finger to get in.
    guard let access = SecAccessControlCreateWithFlags(
        nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .biometryCurrentSet], &problem)
    else {
        throw Failure("failed", problem?.takeRetainedValue())
    }
    let key = try SecureEnclave.P256.KeyAgreement.PrivateKey(accessControl: access)
    return Reply(key: key.dataRepresentation, publicKey: key.publicKey.x963Representation)
}

/// Shows Apple's fingerprint sign inside OpsLocker's window, which takes the place
/// of the macOS box. macOS listens to the sensor only while that window is in
/// front, so a finger meant for another app cannot open the vault.
final class Sign {
    private static let lock = NSLock()
    private static var current: Sign?

    let context: LAContext
    private var view: LAAuthenticationView? // used on the main thread only
    private var ended = false

    init(_ context: LAContext) {
        self.context = context
        Sign.lock.lock()
        let old = Sign.current
        Sign.current = self
        Sign.lock.unlock()
        old?.end()
    }

    static func now() -> Sign? {
        lock.lock()
        defer { lock.unlock() }
        return current
    }

    var isCurrent: Bool { Sign.now() === self }

    /// The view has to exist before the question is asked, so this waits for it.
    func show(in window: NSWindow, at spot: Spot) {
        DispatchQueue.main.sync {
            guard !ended, let content = window.contentView else { return }
            let view = LAAuthenticationView(context: context, controlSize: .regular)
            view.frame.size = view.fittingSize
            content.addSubview(view, positioned: .above, relativeTo: nil)
            self.view = view
            place(spot)
        }
    }

    func move(to spot: Spot) { DispatchQueue.main.async { self.place(spot) } }

    private func place(_ spot: Spot) {
        guard let view, let content = view.superview else { return }
        let size = view.frame.size
        let middle = content.isFlipped ? spot.y : content.bounds.height - spot.y
        view.setFrameOrigin(NSPoint(x: spot.x - size.width / 2, y: middle - size.height / 2))
    }

    func end() {
        Sign.lock.lock()
        if Sign.current === self { Sign.current = nil }
        Sign.lock.unlock()
        context.invalidate()
        DispatchQueue.main.async {
            self.ended = true
            self.view?.removeFromSuperview()
            self.view = nil
        }
    }
}

func agree(_ request: Request, _ window: NSWindow?) throws -> Reply {
    let context = LAContext()
    context.localizedFallbackTitle = "" // the password is in OpsLocker's own window
    var sign: Sign?
    if request.spot != nil, window != nil { sign = Sign(context) }
    defer { sign?.end() }

    // Stay out of the way while the Mac itself is waiting for a fingerprint.
    while screenIsLocked() {
        if let sign, !sign.isCurrent { throw Failure("interrupted") }
        Thread.sleep(forTimeInterval: 0.5)
    }
    try requireTouchID(context)
    if let sign, let window, let spot = request.spot { sign.show(in: window, at: spot) }

    let done = DispatchSemaphore(value: 0)
    var refused: Error?
    context.evaluatePolicy(biometrics, localizedReason: "unlock your vault") { ok, error in
        if !ok { refused = error ?? LAError(.authenticationFailed) }
        done.signal()
    }
    if sign != nil {
        done.wait()
    } else if done.wait(timeout: .now() + 90) == .timedOut {
        context.invalidate()
        throw Failure("interrupted")
    }
    if let refused {
        switch (refused as? LAError)?.code {
        case .userCancel, .userFallback: throw Failure("cancelled", refused)
        case .appCancel, .systemCancel, .invalidContext: throw Failure("interrupted", refused)
        case .biometryLockout: throw Failure("lockout", refused)
        case .biometryNotAvailable, .biometryDisconnected: throw Failure("unavailable", refused)
        case .authenticationFailed: throw Failure("nomatch", refused)
        default: throw Failure("failed", refused)
        }
    }
    if let sign, !sign.isCurrent { throw Failure("interrupted") }
    do {
        let peer = try P256.KeyAgreement.PublicKey(x963Representation: request.peer)
        let key = try SecureEnclave.P256.KeyAgreement.PrivateKey(
            dataRepresentation: request.key, authenticationContext: context)
        let secret = try key.sharedSecretFromKeyAgreement(with: peer)
        return Reply(secret: secret.withUnsafeBytes { Data($0) })
    } catch {
        // Cancelled at the last moment, so the key is fine.
        if let sign, !sign.isCurrent { throw Failure("interrupted", error) }
        // The finger was right, so the key itself no longer works. That happens
        // when fingerprints were added or removed.
        throw Failure("stale", error)
    }
}

func answer(_ command: String, _ input: Data, _ window: NSWindow?) throws -> Reply {
    switch command {
    case "status": try requireTouchID(LAContext())
    case "create": return try create()
    case "agree": return try agree(JSONDecoder().decode(Request.self, from: input), window)
    case "move": Sign.now()?.move(to: try JSONDecoder().decode(Spot.self, from: input))
    case "cancel": Sign.now()?.end()
    default: throw Failure("failed")
    }
    return Reply()
}

/// Returns JSON that the caller has to free. Never call it on the main thread:
/// "agree" waits there for the window.
@_cdecl("opslocker_touch")
public func touch(_ command: UnsafePointer<CChar>, _ input: UnsafePointer<CChar>,
                  _ window: UnsafeMutableRawPointer?) -> UnsafeMutablePointer<CChar>? {
    autoreleasepool {
        let owner = window.map { Unmanaged<NSWindow>.fromOpaque($0).takeUnretainedValue() }
        var reply: Reply
        do {
            reply = try answer(String(cString: command), Data(String(cString: input).utf8), owner)
        } catch let failure as Failure {
            reply = Reply(error: failure.code, detail: failure.cause.map { String(describing: $0) })
        } catch {
            reply = Reply(error: "failed", detail: String(describing: error))
        }
        guard let out = try? JSONEncoder().encode(reply) else { return nil }
        return strdup(String(decoding: out, as: UTF8.self))
    }
}
