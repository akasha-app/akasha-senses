/// Errors are codes without a message, because a message could carry paths or
/// source content.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Error {
    Usage,
    InvalidDataRoot,
    MissingConfig,
    InvalidConfig,
    StoreUnavailable,
    SkillConflict,
    InvalidConsumer,
    UnknownSequence,
    Failed,
}

pub type Result<T, E = Error> = std::result::Result<T, E>;

impl Error {
    pub fn code(self) -> &'static str {
        match self {
            Self::Usage => "usage",
            Self::InvalidDataRoot => "invalid_data_root",
            Self::MissingConfig => "missing_config",
            Self::InvalidConfig => "invalid_config",
            Self::StoreUnavailable => "store_unavailable",
            Self::SkillConflict => "skill_conflict",
            Self::InvalidConsumer => "invalid_consumer",
            Self::UnknownSequence => "unknown_sequence",
            Self::Failed => "failed",
        }
    }

    pub fn to_json(self) -> String {
        format!(r#"{{"error":"{}"}}"#, self.code())
    }
}

impl From<std::io::Error> for Error {
    fn from(_: std::io::Error) -> Self {
        Self::Failed
    }
}

impl From<rusqlite::Error> for Error {
    fn from(_: rusqlite::Error) -> Self {
        Self::Failed
    }
}

impl From<serde_json::Error> for Error {
    fn from(_: serde_json::Error) -> Self {
        Self::Failed
    }
}
