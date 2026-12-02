/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webauthn

import (
	"crypto/x509"
	"errors"
	"fmt"
	"time"
)

// attestation holds the values that the check of a proof of a credential
// needs.
type attestation struct {
	// Format names the format of the proof.
	Format string
	// Statement is the statement of the proof.
	Statement cborValue
	// AuthData is the data of the authenticator.
	AuthData []byte
	// ClientDataHash is the hash of the data of the client.
	ClientDataHash []byte
	// RPIDHash is the hash of the identifier of the instance.
	RPIDHash []byte
	// CredentialID is the identifier of the credential.
	CredentialID []byte
	// CredentialPublicKey is the public key of the credential, in the form of
	// COSE.
	CredentialPublicKey []byte
	// AAGUID is the identifier of the model of the authenticator.
	AAGUID []byte
	// Key is the key of the credential.
	Key *coseKey
}

// The names of the formats of a proof that the port reads.
const (
	// attestationFormatNone is a proof without a statement.
	attestationFormatNone = "none"
	// attestationFormatPacked is a proof with a signature of the key of the
	// credential or of the certificate of the maker of the authenticator.
	attestationFormatPacked = "packed"
	// attestationFormatFIDOU2F is a proof with a signature of the certificate
	// of the maker of the authenticator, the way the keys of U2F prove
	// themselves.
	attestationFormatFIDOU2F = "fido-u2f"
)

// verifyAttestation checks the proof of a credential.
//
// The rules are the ones of the upstream verifyRegistrationResponse of the
// package @simplewebauthn/server: the proof has to be of a format that the
// instance knows, and the statement of it has to be a valid one.
func verifyAttestation(a attestation) (bool, error) {
	switch a.Format {
	case attestationFormatNone:
		// The proof without a statement is the weakest one, so there is
		// nothing else to check.
		if len(a.Statement.entries) != 0 {
			return false, errors.New("webauthn: the proof without a statement holds one")
		}
		return true, nil
	case attestationFormatPacked:
		return verifyAttestationPacked(a)
	case attestationFormatFIDOU2F:
		return verifyAttestationFIDOU2F(a)
	}
	return false, fmt.Errorf("webauthn: the format of the proof %q is not supported", a.Format)
}

// verifyAttestationPacked checks a proof of the format packed.
//
// The rules are the ones of the upstream verifyAttestationPacked of the
// package @simplewebauthn/server: the signature of the proof is made either
// by the key of the credential itself or by the certificate of the maker of
// the authenticator.
func verifyAttestationPacked(a attestation) (bool, error) {
	signature, err := statementBytes(a.Statement, "sig")
	if err != nil {
		return false, fmt.Errorf("webauthn: the proof holds no signature: %w", err)
	}

	algorithm, err := statementNumber(a.Statement, "alg")
	if err != nil {
		return false, fmt.Errorf("webauthn: the proof holds no algorithm: %w", err)
	}

	base := make([]byte, 0, len(a.AuthData)+len(a.ClientDataHash))
	base = append(base, a.AuthData...)
	base = append(base, a.ClientDataHash...)

	// The proof without a certificate is made by the key of the credential
	// itself.
	certificates, ok := textEntry(a.Statement, "x5c")
	if !ok {
		public, err := a.Key.publicKey()
		if err != nil {
			return false, err
		}
		return verifySignature(public, algorithm, base, signature)
	}

	// The proof with a certificate is made by the maker of the
	// authenticator.
	certificate, err := leafCertificate(certificates)
	if err != nil {
		return false, err
	}
	if err := checkAttestationCertificate(certificate); err != nil {
		return false, err
	}

	return verifySignature(certificate.PublicKey, algorithm, base, signature)
}

// verifyAttestationFIDOU2F checks a proof of the format fido-u2f.
//
// The rules are the ones of the upstream verifyAttestationFIDOU2F of the
// package @simplewebauthn/server: the signature is made by the certificate of
// the maker of the authenticator, and it covers the key of the credential in
// the form that the keys of U2F use.
func verifyAttestationFIDOU2F(a attestation) (bool, error) {
	signature, err := statementBytes(a.Statement, "sig")
	if err != nil {
		return false, fmt.Errorf("webauthn: the proof holds no signature: %w", err)
	}

	certificates, ok := textEntry(a.Statement, "x5c")
	if !ok {
		return false, errors.New("webauthn: the proof holds no certificate of the maker of the authenticator")
	}
	certificate, err := leafCertificate(certificates)
	if err != nil {
		return false, err
	}

	// The model of the authenticator has to be the one of the keys of U2F.
	for _, value := range a.AAGUID {
		if value != 0 {
			return false, fmt.Errorf("webauthn: the model of the authenticator is %x, which is not the one of the keys of U2F", a.AAGUID)
		}
	}

	publicKey, err := u2fPublicKey(a.Key)
	if err != nil {
		return false, err
	}

	base := make([]byte, 0, 1+len(a.RPIDHash)+len(a.ClientDataHash)+len(a.CredentialID)+len(publicKey))
	base = append(base, 0x00)
	base = append(base, a.RPIDHash...)
	base = append(base, a.ClientDataHash...)
	base = append(base, a.CredentialID...)
	base = append(base, publicKey...)

	return verifySignature(certificate.PublicKey, coseAlgES256, base, signature)
}

// u2fPublicKey returns the key of a credential in the form that the keys of
// U2F use, which is the point of a curve without its head.
//
// The rules are the ones of the upstream convertCOSEtoPKCS of the package
// @simplewebauthn/server.
func u2fPublicKey(key *coseKey) ([]byte, error) {
	if key.KeyType != coseKeyTypeEC2 {
		return nil, errors.New("webauthn: the key of the credential is not a key of a curve")
	}
	if key.Curve != coseCurveP256 {
		return nil, fmt.Errorf("webauthn: the curve %d is not supported", key.Curve)
	}
	if len(key.X) != 32 || len(key.Y) != 32 {
		return nil, errors.New("webauthn: the parts of the key of the credential do not have the length of the curve")
	}

	out := make([]byte, 0, 65)
	out = append(out, 0x04)
	out = append(out, key.X...)
	out = append(out, key.Y...)
	return out, nil
}

// leafCertificate returns the certificate of the maker of the authenticator.
//
// The rules are the ones of the upstream getCertificateInfo of the package
// @simplewebauthn/server, which reads the first certificate of the chain.
func leafCertificate(value cborValue) (*x509.Certificate, error) {
	if value.kind != cborArray {
		return nil, errors.New("webauthn: the chain of the certificates of the proof is not a list")
	}
	if len(value.array) == 0 {
		return nil, errors.New("webauthn: the chain of the certificates of the proof is empty")
	}

	raw, ok := value.array[0].byteString()
	if !ok {
		return nil, errors.New("webauthn: the certificate of the maker of the authenticator is not a byte string")
	}

	certificate, err := x509.ParseCertificate(raw)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the certificate of the maker of the authenticator is not a certificate: %w", err)
	}
	return certificate, nil
}

// checkAttestationCertificate checks the certificate of the maker of the
// authenticator.
//
// The rules are the ones of the upstream getCertificateInfo of the package
// @simplewebauthn/server: the certificate names the maker of the
// authenticator, and it is a certificate of a leaf.
func checkAttestationCertificate(certificate *x509.Certificate) error {
	subject := certificate.Subject

	if len(subject.OrganizationalUnit) != 1 || subject.OrganizationalUnit[0] != "Authenticator Attestation" {
		return errors.New("webauthn: the certificate of the maker of the authenticator is not one of an attestation")
	}
	if subject.CommonName == "" {
		return errors.New("webauthn: the certificate of the maker of the authenticator holds no name")
	}
	if len(subject.Organization) == 0 {
		return errors.New("webauthn: the certificate of the maker of the authenticator holds no organization")
	}
	if len(subject.Country) != 1 || len(subject.Country[0]) != 2 {
		return errors.New("webauthn: the certificate of the maker of the authenticator holds no country of two letters")
	}
	if certificate.IsCA {
		return errors.New("webauthn: the certificate of the maker of the authenticator is one of an authority")
	}
	if certificate.Version != 3 {
		return fmt.Errorf("webauthn: the certificate of the maker of the authenticator is of the version %d, want 3", certificate.Version)
	}

	now := time.Now()
	if now.Before(certificate.NotBefore) {
		return fmt.Errorf("webauthn: the certificate of the maker of the authenticator is not good before %s", certificate.NotBefore)
	}
	if now.After(certificate.NotAfter) {
		return fmt.Errorf("webauthn: the certificate of the maker of the authenticator is not good after %s", certificate.NotAfter)
	}

	return nil
}

// statementBytes returns the bytes of an entry of a statement of a proof.
func statementBytes(statement cborValue, key string) ([]byte, error) {
	value, ok := textEntry(statement, key)
	if !ok {
		return nil, fmt.Errorf("the statement holds no '%s'", key)
	}
	raw, ok := value.byteString()
	if !ok {
		return nil, fmt.Errorf("the '%s' of the statement is not a byte string", key)
	}
	return raw, nil
}

// statementNumber returns the number of an entry of a statement of a proof.
func statementNumber(statement cborValue, key string) (int64, error) {
	value, ok := textEntry(statement, key)
	if !ok {
		return 0, fmt.Errorf("the statement holds no '%s'", key)
	}
	number, ok := value.integer()
	if !ok {
		return 0, fmt.Errorf("the '%s' of the statement is not a number", key)
	}
	return number, nil
}
