use crate::error::{Error, Result};
use crate::paths;
use std::fs::{self, DirBuilder, OpenOptions};
use std::io::{ErrorKind, Write};
use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt};
use std::path::{Path, PathBuf};

const SKILLS: [(&str, &str); 1] = [(
    "akasha-senses/SKILL.md",
    include_str!("../skills/akasha-senses/SKILL.md"),
)];

/// Returns the files written; an identical one is left as it is.
pub fn install(dir: &Path) -> Result<Vec<PathBuf>> {
    let mut installed = Vec::new();
    for (name, content) in SKILLS {
        let target = paths::join(dir, name);
        match fs::read(&target) {
            Ok(existing) if existing == content.as_bytes() => continue,
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Ok(_) => return Err(Error::SkillConflict),
            Err(error) => return Err(error.into()),
        }
        if let Some(parent) = target.parent() {
            DirBuilder::new()
                .recursive(true)
                .mode(0o755)
                .create(parent)?;
        }
        OpenOptions::new()
            .write(true)
            .create(true)
            .truncate(true)
            .mode(0o644)
            .open(&target)?
            .write_all(content.as_bytes())?;
        installed.push(target);
    }
    Ok(installed)
}
