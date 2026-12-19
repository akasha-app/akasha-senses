use super::change::{Change, ChangeKind, new_id};
use super::exclusion::{Places, rules};
use super::tasks::{self, Answer, DueTask};
use super::{Engine, UNREADABLE};
use crate::config::{Config, Kind, Source};
use crate::error::{Error, Result};
use crate::sessions::Entry;
use crate::store::RawText;
use crate::{json, paths, time};
use rusqlite::params;
use serde::Serialize;
use std::collections::{BTreeMap, HashMap};
use std::fs::File;
use std::path::{Path, PathBuf};

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct SourceResult {
    pub source: String,
    pub changes: usize,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
    /// When the source expects its next change, in milliseconds since the Unix
    /// epoch.
    #[serde(skip)]
    pub next: Option<i64>,
}

/// One source being read inside a transaction.
pub(super) struct Run<'a> {
    pub engine: &'a Engine,
    pub source: &'a Source,
    /// The first run records what exists without reporting it.
    pub quiet: bool,
    pub places: Places,
    excluded: HashMap<String, bool>,
    rules: String,
    real: PathBuf,
    observed: i64,
    count: usize,
    problem: Option<&'static str>,
}

/// What a change says beyond what every change has.
#[derive(Default)]
pub(super) struct Content {
    pub location: String,
    pub entries: Vec<Entry>,
    pub text: Option<String>,
    pub diff: String,
    pub due: Option<DueTask>,
    pub truncated: bool,
}

/// What each task source answered.
pub(crate) type Asked = HashMap<String, Result<Answer, &'static str>>;

/// Asks before anything is locked, so that a slow command cannot hold up
/// other commands. Occasions are only ever added to those already reported, so
/// an answer that was overtaken by another does no harm.
pub(crate) fn ask(sources: &[&Source]) -> Asked {
    let tasks = sources.iter().filter(|source| source.kind == Kind::Task);
    tasks
        .map(|source| (source.id.clone(), tasks::ask(source)))
        .collect()
}

impl Engine {
    pub fn sync(&self) -> Result<Vec<SourceResult>> {
        let sources: Vec<_> = self.config.sources.iter().collect();
        let asked = ask(&sources);
        self.sync_locked(&self.store.lock_sync()?, &sources, asked)
    }

    /// Reads the sources by the configuration as it is once no other process
    /// synchronizes. An older one could store what is excluded by now, or
    /// forget a source that was added.
    pub fn sync_latest(&mut self, load: &dyn Fn() -> Result<Config>) -> Result<Vec<SourceResult>> {
        let asked = ask(&self.config.sources.iter().collect::<Vec<_>>());
        let lock = self.store.lock_sync()?;
        self.config = load()?;
        let sources: Vec<_> = self.config.sources.iter().collect();
        self.sync_locked(&lock, &sources, asked)
    }

    pub(crate) fn sync_locked(
        &self,
        _lock: &File,
        sources: &[&Source],
        mut asked: Asked,
    ) -> Result<Vec<SourceResult>> {
        self.forget_removed_sources()?;
        let results = sources
            .iter()
            .map(|source| {
                let answer = match source.kind {
                    Kind::Task => asked
                        .remove(&source.id)
                        .unwrap_or_else(|| tasks::ask(source)),
                    _ => Ok(Answer::default()),
                };
                self.sync_source(source, answer)
            })
            .collect::<Result<_>>()?;
        self.expire()?;
        Ok(results)
    }

    /// An error aborts the run of a source: nothing it found is recorded and
    /// its previous state stays the baseline. Only a failure of the store ends
    /// the whole run, because no other source could be recorded either.
    fn sync_source(
        &self,
        source: &Source,
        asked: Result<Answer, &'static str>,
    ) -> Result<SourceResult> {
        let Answer { due, next } = match asked {
            Ok(answer) => answer,
            Err(problem) => return Ok(self.finish(source, 0, Some(problem), None)),
        };
        let observed = (self.now)();
        let result = self.store.transaction(|| {
            let mut run = Run {
                engine: self,
                source,
                quiet: self.start_over_if_changed(source)? && !source.backfill,
                places: Places::new(&self.config.exclude),
                excluded: HashMap::new(),
                rules: rules(&self.config.exclude)?,
                real: paths::resolve_existing(source.root()),
                observed,
                count: 0,
                problem: None,
            };
            match source.kind {
                Kind::Claude | Kind::Codex => run.sessions()?,
                Kind::Markdown => run.notes()?,
                Kind::Task => run.tasks(due)?,
            }
            Ok((run.count, run.problem))
        });
        let (changes, problem) = match result {
            Err(error @ Error::Storage(_)) => return Err(error),
            Err(_) => (0, Some(UNREADABLE)),
            Ok(found) => found,
        };
        Ok(self.finish(source, changes, problem, next))
    }

    fn finish(
        &self,
        source: &Source,
        changes: usize,
        problem: Option<&'static str>,
        next: Option<i64>,
    ) -> SourceResult {
        self.record_run(&source.id, problem.unwrap_or_default());
        SourceResult {
            source: source.id.clone(),
            changes,
            error: problem.map(str::to_owned),
            next,
        }
    }

    fn start_over_if_changed(&self, source: &Source) -> Result<bool> {
        let scope = source.scope()?;
        let known = self.store.rows(
            "SELECT scope FROM sources WHERE id=?",
            [&source.id],
            |row| row.get::<_, String>(0),
        )?;
        if known.first() == Some(&scope) {
            return Ok(false);
        }
        self.forget_state(&source.id)?;
        self.store.execute(
            "INSERT INTO sources(id,scope) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET scope=excluded.scope",
            [&source.id, &scope],
        )?;
        Ok(true)
    }

    fn record_run(&self, source: &str, problem: &str) {
        // An empty scope never matches, so a source whose first run failed
        // still starts quietly once it can be read. A failure here loses only
        // what `status` shows; what the run recorded stays valid.
        let _ = self.store.execute(
            "INSERT INTO sources(id,scope,last_run,last_error) VALUES(?,'',?,?) ON CONFLICT(id) DO UPDATE SET last_run=excluded.last_run,last_error=excluded.last_error",
            params![source, (self.now)(), problem],
        );
    }

    fn forget_removed_sources(&self) -> Result<()> {
        let known = self
            .store
            .rows("SELECT id FROM sources", [], |row| row.get::<_, String>(0))?;
        for id in known {
            if self.config.sources.iter().any(|source| source.id == id) {
                continue;
            }
            self.forget_state(&id)?;
            self.store
                .execute("DELETE FROM sources WHERE id=?", [&id])?;
        }
        Ok(())
    }

    fn forget_state(&self, source: &str) -> Result<()> {
        self.store
            .execute("DELETE FROM streams WHERE source=?", [source])?;
        self.store
            .execute("DELETE FROM snapshots WHERE source=?", [source])?;
        Ok(())
    }

    pub(super) fn expire(&self) -> Result<()> {
        let retention = self.config.retention_days.wrapping_mul(24 * 60 * 60);
        let cutoff = (self.now)().wrapping_sub(retention);
        let through = self.store.number(
            "SELECT COALESCE(MAX(seq),0) FROM changes WHERE observed<?",
            [cutoff],
        )?;
        // Reading would otherwise wait for whoever writes at the moment.
        if through == 0 {
            return Ok(());
        }
        self.store.transaction(|| {
            self.store
                .execute("DELETE FROM changes WHERE seq<=?", [through])?;
            self.store.execute(
                "UPDATE meta SET value=MAX(CAST(value AS INTEGER),?) WHERE key='expired_through'",
                [through],
            )?;
            Ok(())
        })
    }
}

impl Run<'_> {
    /// Keeps the first problem met.
    pub fn note(&mut self, problem: &'static str) {
        self.problem.get_or_insert(problem);
    }

    pub fn record(&mut self, change: ChangeKind, entity: &RawText, content: Content) -> Result<()> {
        let change = Change {
            seq: 0,
            id: new_id()?,
            source: self.source.id.clone(),
            kind: self.source.kind,
            entity: json::lossy(&entity.0).into_owned(),
            change,
            observed_at: time::rfc3339(self.observed),
            location: content.location,
            entries: content.entries,
            text: content.text,
            diff: content.diff,
            due: content.due,
            truncated: content.truncated,
        };
        self.count += self.engine.store.execute(
            "INSERT OR IGNORE INTO changes(id,source,observed,root,real,rules,body) VALUES(?,?,?,?,?,?,?)",
            params![
                change.id,
                change.source,
                self.observed,
                self.source.root,
                RawText(paths::bytes(&self.real).to_vec()),
                self.rules,
                json::to_string(&change)?,
            ],
        )?;
        Ok(())
    }

    pub fn excludes_place(&mut self, location: &str) -> bool {
        if let Some(&excluded) = self.excluded.get(location) {
            return excluded;
        }
        let excluded = self.places.cover_resolved(Path::new(location));
        self.excluded.insert(location.to_owned(), excluded);
        excluded
    }
}

/// The entity that marks a directory the quiet first run could not list.
/// Entities are files, so the trailing separator cannot collide.
pub(super) fn pending_dir(rel: &Path) -> RawText {
    RawText([paths::bytes(rel), b"/"].concat())
}

/// Whether an entity lies below such a directory, so content it held before
/// the source was added is not reported once it can be read.
pub(super) fn is_below_pending_dir<T>(known: &BTreeMap<RawText, T>, entity: &RawText) -> bool {
    let name = &entity.0;
    let separators = (0..name.len()).filter(|&at| name[at] == b'/');
    separators
        .map(|at| RawText(name[..=at].to_vec()))
        .any(|dir| known.contains_key(&dir))
}
