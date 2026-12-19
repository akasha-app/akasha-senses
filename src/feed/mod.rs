//! Detects changes in configured sources, records them, and serves them to
//! consumers until each acknowledges them.

mod change;
mod exclusion;
mod notes;
mod read;
mod streams;
mod sync;
mod tasks;
mod walk;

pub use change::*;
pub use read::*;
pub use sync::*;
pub use tasks::DueTask;
pub(crate) use tasks::stop_asking;

use crate::config::Config;
use crate::store::Store;

pub(super) const UNREADABLE: &str = "unreadable";
pub(super) const TOO_LARGE: &str = "too_large";
pub(super) const COMMAND_MISSING: &str = "command_missing";
pub(super) const COMMAND_FAILED: &str = "command_failed";

/// The largest note or session line that is read.
pub(super) const MAX_SOURCE_BYTES: usize = 16 << 20;

pub struct Engine {
    pub store: Store,
    pub config: Config,
    /// The current time in seconds since the Unix epoch.
    pub now: Box<dyn Fn() -> i64>,
}
