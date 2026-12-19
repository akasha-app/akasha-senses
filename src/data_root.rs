use crate::error::{Error, Result};
use crate::paths;
use std::env;
use std::fs::{self, DirBuilder};
use std::io;
use std::os::unix::fs::{DirBuilderExt, PermissionsExt};
use std::path::{Path, PathBuf};

/// The directory Akasha's components keep their data below.
pub fn from_env() -> Result<PathBuf> {
    match env::var_os("AKASHA_DATA") {
        Some(root) => Some(PathBuf::from(root)).filter(|root| root.is_absolute()),
        None => env::var_os("HOME")
            .filter(|home| !home.is_empty())
            .map(|home| paths::join(Path::new(&home), ".local/share/akasha")),
    }
    .ok_or(Error::Configuration(
        "AKASHA_DATA must be an absolute path, or unset with a home directory.",
    ))
}

/// Creates the directory if needed and refuses one that others may enter or
/// that a link leads elsewhere.
pub fn private_dir(path: &Path) -> io::Result<()> {
    DirBuilder::new().recursive(true).mode(0o700).create(path)?;
    let metadata = fs::symlink_metadata(path)?;
    if !metadata.is_dir() || metadata.permissions().mode() & 0o077 != 0 {
        return Err(io::ErrorKind::PermissionDenied.into());
    }
    Ok(())
}
