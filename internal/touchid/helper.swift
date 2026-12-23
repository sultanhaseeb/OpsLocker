// The Touch ID helper for macOS. OpsLocker starts it for one request at a time:
//
//   status   can this Mac use Touch ID?
//   create   make a key in the Secure Enclave that needs a fingerprint
//   agree    ask for a fingerprint, then do a key agreement with that key
//
// It reads and writes JSON. Private keys never leave the Secure Enclave: "key"
// is an encrypted reference that only this Mac's chip can open.

import CryptoKit
import Foundation
import LocalAuthentication
import Security

struct Request: Decodable {
    let key: Data
    let peer: Data
}

struct Reply: Encodable {
    var key: Data?
    var publicKey: Data?
    var secret: Data?
    var error: String?
    var detail: String?
}

func finish(_ reply: Reply) -> Never {
    if let out = try? JSONEncoder().encode(reply) {
        FileHandle.standardOutput.write(out)
    }
    exit(reply.error == nil ? 0 : 1)
}

func fail(_ code: String, _ error: Error? = nil) -> Never {
    finish(Reply(error: code, detail: error.map { String(describing: $0) }))
}

let biometrics = LAPolicy.deviceOwnerAuthenticationWithBiometrics

func requireTouchID(_ context: LAContext) {
    var problem: NSError?
    if !SecureEnclave.isAvailable || !context.canEvaluatePolicy(biometrics, error: &problem) {
        fail("unavailable", problem)
    }
}

func create() -> Never {
    requireTouchID(LAContext())
    var problem: Unmanaged<CFError>?
    // biometryCurrentSet: the key stops working when a fingerprint is added or
    // removed, so nobody can add their own finger to get in.
    guard let access = SecAccessControlCreateWithFlags(
        nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .biometryCurrentSet], &problem)
    else {
        fail("failed", problem?.takeRetainedValue())
    }
    do {
        let key = try SecureEnclave.P256.KeyAgreement.PrivateKey(accessControl: access)
        finish(Reply(key: key.dataRepresentation, publicKey: key.publicKey.x963Representation))
    } catch {
        fail("failed", error)
    }
}

func agree() -> Never {
    let input = FileHandle.standardInput.readDataToEndOfFile()
    guard let request = try? JSONDecoder().decode(Request.self, from: input) else { fail("failed") }

    let context = LAContext()
    context.localizedFallbackTitle = "" // the password is in OpsLocker's own window
    context.localizedCancelTitle = "Use password"
    requireTouchID(context)

    let done = DispatchSemaphore(value: 0)
    var refused: Error?
    context.evaluatePolicy(biometrics, localizedReason: "unlock your vault") { ok, error in
        if !ok { refused = error ?? LAError(.authenticationFailed) }
        done.signal()
    }
    done.wait()
    if let refused {
        switch (refused as? LAError)?.code {
        case .userCancel, .appCancel, .systemCancel, .userFallback: fail("cancelled", refused)
        case .biometryLockout: fail("lockout", refused)
        case .authenticationFailed: fail("nomatch", refused)
        default: fail("failed", refused)
        }
    }
    do {
        let peer = try P256.KeyAgreement.PublicKey(x963Representation: request.peer)
        let key = try SecureEnclave.P256.KeyAgreement.PrivateKey(
            dataRepresentation: request.key, authenticationContext: context)
        let secret = try key.sharedSecretFromKeyAgreement(with: peer)
        finish(Reply(secret: secret.withUnsafeBytes { Data($0) }))
    } catch {
        // The finger was right, so the key itself no longer works. That happens
        // when fingerprints were added or removed.
        fail("stale", error)
    }
}

switch CommandLine.arguments.dropFirst().first {
case "status":
    requireTouchID(LAContext())
    finish(Reply())
case "create": create()
case "agree": agree()
default: fail("failed")
}
