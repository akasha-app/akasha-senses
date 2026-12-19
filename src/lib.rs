//! Detects what changed in one person's sources and hands it to agents.

pub mod cli;
pub mod config;
pub mod data_root;
pub mod error;
pub mod feed;
mod flags;
mod json;
mod paths;
pub mod sessions;
mod skills;
pub mod store;
mod textdiff;
mod time;
mod watch;
