# SPDX-License-Identifier: GPL-3.0-only
"""Issue a validation-only lab leaf. The temporary issuer key never leaves memory."""
from datetime import datetime, timedelta, timezone
from pathlib import Path
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization as ser
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID, ExtendedKeyUsageOID

root = Path(__file__).resolve().parents[1] / ".secrets"
outputs = [root / n for n in ("world-ca.crt", "world.crt", "world.key")]
if all(p.is_file() for p in outputs):
    raise SystemExit(0)
if any(p.exists() for p in outputs):
    raise SystemExit("Incomplete world identity. Refusing to replace material.")

expiry = x509.load_pem_x509_certificate((root / "accounts.crt").read_bytes()).not_valid_after_utc
now = datetime.now(timezone.utc)
if expiry <= now:
    raise SystemExit("Renew the expired lab certificates first, retaining both storage keys.")
issuer = ec.generate_private_key(ec.SECP256R1())
key = ec.generate_private_key(ec.SECP256R1())
name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "Fixture validation CA")])

def builder(subject, private):
    return (x509.CertificateBuilder().issuer_name(name).subject_name(subject)
            .serial_number(x509.random_serial_number()).public_key(private.public_key())
            .not_valid_before(now - timedelta(minutes=1)).not_valid_after(expiry))

ca = (builder(name, issuer).add_extension(x509.BasicConstraints(True, 0), True)
      .add_extension(x509.KeyUsage(False, False, False, False, False, True, True, False, False), True)
      .sign(issuer, hashes.SHA256()))
uri = x509.UniformResourceIdentifier("spiffe://blustone.local/game/fixture")
leaf = (builder(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "Fixture World")]), key)
        .add_extension(x509.BasicConstraints(False, None), True)
        .add_extension(x509.SubjectAlternativeName([uri]), False)
        .add_extension(x509.ExtendedKeyUsage([ExtendedKeyUsageOID.CLIENT_AUTH]), False)
        .add_extension(x509.KeyUsage(True, False, False, False, False, False, False, False, False), True)
        .sign(issuer, hashes.SHA256()))
for path, data in zip(outputs, (ca.public_bytes(ser.Encoding.PEM), leaf.public_bytes(ser.Encoding.PEM),
                               key.private_bytes(ser.Encoding.PEM, ser.PrivateFormat.PKCS8, ser.NoEncryption()))):
    with path.open("xb") as out:
        out.write(data)
