import CryptoKit
import Foundation
import Network
import Security

/// Checking a runner's TLS certificate against the key hash a device got when it paired (spec §4).
/// The certificate is self-signed, so its chain, name, and dates are ignored: only its key counts.
public enum PinnedKey {
    /// SHA-256 of the certificate's public key in X9.63 form, as runners pin it.
    public static func keyHash(certificate: SecCertificate) -> Data? {
        guard let key = SecCertificateCopyKey(certificate),
              let raw = SecKeyCopyExternalRepresentation(key, nil) as Data?
        else { return nil }
        return Data(SHA256.hash(data: raw))
    }

    /// TLS 1.3 options that accept only a runner whose key hashes to `pin`, calling `onWrongKey`
    /// when one doesn't, before anything is sent.
    static func tlsOptions(pin: Data, onWrongKey: @escaping @Sendable () -> Void) -> NWProtocolTLS.Options {
        let options = NWProtocolTLS.Options()
        let security = options.securityProtocolOptions
        sec_protocol_options_set_min_tls_protocol_version(security, .TLSv13)
        sec_protocol_options_set_verify_block(security, { _, trust, complete in
            let chain = SecTrustCopyCertificateChain(sec_trust_copy_ref(trust).takeRetainedValue()) as? [SecCertificate]
            let matches = chain?.first.flatMap(keyHash(certificate:)) == pin
            if !matches { onWrongKey() }
            complete(matches)
        }, DispatchQueue(label: "trestle.pin"))
        return options
    }
}
