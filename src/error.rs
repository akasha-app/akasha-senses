use std::io::ErrorKind;

/// Why a command failed. Messages are fixed, so that none can carry a path or
/// source content into a log.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Error {
    Malformed(&'static str),
    Configuration(&'static str),
    Storage(&'static str),
    Io(ErrorKind),
    SkillConflict,
    InvalidConsumer,
    UnknownSequence,
}

pub type Result<T, E = Error> = std::result::Result<T, E>;

impl Error {
    pub fn code(self) -> &'static str {
        match self {
            Self::Malformed(_) => "malformed_request",
            Self::Configuration(_) => "invalid_configuration",
            Self::Storage(_) => "storage_error",
            Self::Io(_) => "io_error",
            Self::SkillConflict => "skill_conflict",
            Self::InvalidConsumer => "invalid_consumer",
            Self::UnknownSequence => "unknown_sequence",
        }
    }

    fn message(self) -> String {
        match self {
            Self::Malformed(why) | Self::Configuration(why) | Self::Storage(why) => why.into(),
            Self::Io(kind) => format!("A file or stream failed: {kind}."),
            Self::SkillConflict => "The installed skill was edited and is left as it is.".into(),
            Self::InvalidConsumer => {
                "A consumer is named with lowercase letters, digits and `-`.".into()
            }
            Self::UnknownSequence => "No change with this sequence was recorded.".into(),
        }
    }

    pub fn to_json(self) -> String {
        serde_json::json!({"error": {"code": self.code(), "message": self.message()}}).to_string()
    }
}

impl From<std::io::Error> for Error {
    fn from(error: std::io::Error) -> Self {
        Self::Io(error.kind())
    }
}

impl From<rusqlite::Error> for Error {
    fn from(_: rusqlite::Error) -> Self {
        Self::Storage("The database cannot be read or written.")
    }
}

impl From<serde_json::Error> for Error {
    fn from(_: serde_json::Error) -> Self {
        Self::Storage("A recorded change cannot be read.")
    }
}
