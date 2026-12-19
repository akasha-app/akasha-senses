use crate::error::{Error, Result};
use crate::{data_root, paths};
use rusqlite::types::{Assign, FromSql, FromSqlResult, ValueRef};
use rusqlite::{
    Connection, ErrorCode, OpenFlags, Params, Row, ToSql, Transaction, TransactionBehavior,
};
use std::fs::{self, File, OpenOptions, Permissions};
use std::io::{self, ErrorKind};
use std::os::unix::fs::{OpenOptionsExt, PermissionsExt};
use std::path::{Path, PathBuf};
use std::thread;
use std::time::{Duration, Instant};

const SCHEMA: &str = "
PRAGMA journal_mode=WAL;
PRAGMA synchronous=FULL;
CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL);
INSERT OR IGNORE INTO meta VALUES('schema','1');
INSERT OR IGNORE INTO meta VALUES('expired_through','0');
CREATE TABLE IF NOT EXISTS sources(id TEXT PRIMARY KEY,scope TEXT NOT NULL,last_run INTEGER NOT NULL DEFAULT 0,last_error TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS streams(source TEXT NOT NULL,entity TEXT NOT NULL,offset INTEGER NOT NULL,head TEXT NOT NULL,state TEXT NOT NULL,PRIMARY KEY(source,entity));
CREATE TABLE IF NOT EXISTS snapshots(source TEXT NOT NULL,entity TEXT NOT NULL,hash TEXT NOT NULL,body TEXT,PRIMARY KEY(source,entity));
CREATE TABLE IF NOT EXISTS changes(seq INTEGER PRIMARY KEY AUTOINCREMENT,id TEXT UNIQUE NOT NULL,source TEXT NOT NULL,observed INTEGER NOT NULL,root TEXT NOT NULL,real TEXT NOT NULL,rules TEXT NOT NULL,body TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS changes_observed ON changes(observed);
CREATE TABLE IF NOT EXISTS consumers(name TEXT PRIMARY KEY,acked INTEGER NOT NULL);
";

const UNWRITABLE: fn(io::Error) -> Error =
    |_| Error::Storage("A file of the store cannot be written.");

const PATIENCE: Duration = Duration::from_secs(60);

pub struct Store {
    connection: Connection,
    path: PathBuf,
}

/// Text that need not be valid UTF-8: note contents and file names.
#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub(crate) struct RawText(pub Vec<u8>);

impl ToSql for RawText {
    fn to_sql(&self, target: Assign) -> rusqlite::Result<()> {
        ValueRef::Text(&self.0).to_sql(target)
    }
}

impl FromSql for RawText {
    fn column_result(value: ValueRef) -> FromSqlResult<Self> {
        Ok(Self(value.as_bytes()?.to_vec()))
    }
}

/// Creates the private directory of the store and returns where its database
/// is kept, refusing anything else found in that place.
fn prepare(root: &Path) -> io::Result<PathBuf> {
    data_root::private_dir(&paths::join(root, "senses"))?;
    let path = paths::resolve(root)?.join("senses/senses.sqlite3");
    match fs::symlink_metadata(&path) {
        Ok(metadata) if !metadata.is_file() => Err(ErrorKind::PermissionDenied.into()),
        Err(error) if error.kind() != ErrorKind::NotFound => Err(error),
        _ => Ok(path),
    }
}

/// SQLite does not wait by itself while another process that opens a new
/// database at the same moment turns on write-ahead logging.
fn create_schema(connection: &Connection) -> rusqlite::Result<()> {
    let started = Instant::now();
    loop {
        match connection.execute_batch(SCHEMA) {
            Err(error)
                if error.sqlite_error_code() == Some(ErrorCode::DatabaseBusy)
                    && started.elapsed() < PATIENCE =>
            {
                thread::sleep(Duration::from_millis(10));
            }
            result => return result,
        }
    }
}

impl Store {
    pub fn open(root: &Path) -> Result<Self> {
        let path = prepare(root).map_err(|error| match error.kind() {
            ErrorKind::PermissionDenied => Error::Storage(
                "The `senses` directory and its database must be the person's own and private.",
            ),
            _ => Error::Storage("The `senses` directory cannot be used."),
        })?;
        let connection = Connection::open_with_flags(
            &path,
            OpenFlags::SQLITE_OPEN_READ_WRITE | OpenFlags::SQLITE_OPEN_CREATE,
        )?;
        // Reading a large source for the first time occupies the store for long,
        // and an agent must be able to acknowledge meanwhile.
        connection.busy_timeout(PATIENCE)?;
        fs::set_permissions(&path, Permissions::from_mode(0o600)).map_err(UNWRITABLE)?;
        create_schema(&connection)?;
        let store = Self { connection, path };
        if store.meta("schema")? != "1" {
            return Err(Error::Storage("Another version of Senses wrote the data."));
        }
        Ok(store)
    }

    /// Makes concurrent synchronizations wait for each other, so a source is
    /// never compared against a baseline another process is about to replace.
    /// The lock is released when the returned file is dropped.
    pub(crate) fn lock_sync(&self) -> Result<File> {
        let mut path = self.path.clone().into_os_string();
        path.push(".sync.lock");
        let file = OpenOptions::new()
            .read(true)
            .write(true)
            .create(true)
            .truncate(false)
            .mode(0o600)
            .open(path)
            .map_err(UNWRITABLE)?;
        file.lock().map_err(UNWRITABLE)?;
        Ok(file)
    }

    /// Runs `work` as one write; an error leaves the store unchanged.
    pub(crate) fn transaction<T>(&self, work: impl FnOnce() -> Result<T>) -> Result<T> {
        let transaction =
            Transaction::new_unchecked(&self.connection, TransactionBehavior::Immediate)?;
        let result = work()?;
        transaction.commit()?;
        Ok(result)
    }

    pub(crate) fn execute(&self, sql: &str, params: impl Params) -> Result<usize> {
        Ok(self.connection.prepare_cached(sql)?.execute(params)?)
    }

    pub(crate) fn rows<T>(
        &self,
        sql: &str,
        params: impl Params,
        read: impl FnMut(&Row) -> rusqlite::Result<T>,
    ) -> Result<Vec<T>> {
        let mut statement = self.connection.prepare_cached(sql)?;
        let rows = statement.query_map(params, read)?;
        Ok(rows.collect::<rusqlite::Result<_>>()?)
    }

    pub(crate) fn number(&self, sql: &str, params: impl Params) -> Result<i64> {
        Ok(self
            .connection
            .prepare_cached(sql)?
            .query_row(params, |row| row.get(0))?)
    }

    pub(crate) fn expired_through(&self) -> Result<i64> {
        Ok(self.meta("expired_through")?.parse().unwrap_or(0))
    }

    fn meta(&self, key: &str) -> Result<String> {
        Ok(self
            .connection
            .query_row("SELECT value FROM meta WHERE key=?", [key], |row| {
                row.get(0)
            })?)
    }
}
