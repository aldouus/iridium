use crate::{Error, Result};
use aes_gcm::{
    Aes256Gcm, KeyInit, Nonce,
    aead::{Aead, OsRng, Payload, rand_core::RngCore},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use sha2::{Digest, Sha256};
use std::{fs, io::Write, path::Path};

pub fn random() -> String {
    let mut bytes = [0; 32];
    OsRng.fill_bytes(&mut bytes);
    B64.encode(bytes)
}

pub fn digest(s: &str) -> String {
    B64.encode(Sha256::digest(s))
}

pub fn key(db: &str) -> std::io::Result<String> {
    if let Ok(value) = std::env::var("MAIL_DATA_KEY") {
        return Ok(value);
    }
    if db == ":memory:" {
        return Ok(random());
    }
    let file = format!("{db}.key");
    if Path::new(&file).exists() {
        return fs::read_to_string(file);
    }
    if Path::new(db).metadata().is_ok_and(|m| m.len() > 0) {
        return Err(std::io::Error::other("The database key is missing."));
    }
    let mut options = fs::OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    let mut out = options.open(file)?;
    let value = random();
    out.write_all(value.as_bytes())?;
    out.sync_all()?;
    Ok(value)
}

pub struct Vault(Aes256Gcm);
impl Vault {
    pub fn new(key: &str) -> Result<Self> {
        let bytes = B64
            .decode(key.trim())
            .map_err(|_| Error::Bad("Invalid data key."))?;
        Ok(Self(
            Aes256Gcm::new_from_slice(&bytes).map_err(|_| Error::Bad("Use a 32-byte data key."))?,
        ))
    }
    pub fn seal(&self, context: &str, value: &str) -> Result<Vec<u8>> {
        let mut nonce = [0; 12];
        OsRng.fill_bytes(&mut nonce);
        let data = self
            .0
            .encrypt(
                Nonce::from_slice(&nonce),
                Payload {
                    msg: value.as_bytes(),
                    aad: context.as_bytes(),
                },
            )
            .map_err(|_| Error::Internal)?;
        Ok([nonce.as_slice(), &data].concat())
    }
    pub fn open(&self, context: &str, bytes: &[u8]) -> Result<String> {
        let (nonce, data) = bytes.split_at_checked(12).ok_or(Error::Internal)?;
        let clear = self
            .0
            .decrypt(
                Nonce::from_slice(nonce),
                Payload {
                    msg: data,
                    aad: context.as_bytes(),
                },
            )
            .map_err(|_| Error::Internal)?;
        String::from_utf8(clear).map_err(|_| Error::Internal)
    }
}
