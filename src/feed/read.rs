use super::Engine;
use super::change::Change;
use super::exclusion::{Places, covers_entry, rules};
use crate::config::{Exclude, Kind, is_name};
use crate::error::{Error, Result};
use crate::store::RawText;
use crate::{json, paths, time};
use rusqlite::params;
use serde::Serialize;
use std::collections::BTreeSet;

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Page {
    pub consumer: String,
    pub changes: Vec<Change>,
    pub more: bool,
    pub missed: bool,
    pub errors: Vec<SourceError>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct SourceError {
    pub source: String,
    pub error: String,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Status {
    pub sources: Vec<SourceStatus>,
    pub consumers: Vec<ConsumerStatus>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct SourceStatus {
    pub source: String,
    pub kind: Kind,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub last_run: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub error: String,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct ConsumerStatus {
    pub consumer: String,
    pub acked: i64,
    pub waiting: i64,
}

struct Position {
    /// `None` until the consumer first reads or acknowledges.
    acked: Option<i64>,
    expired: i64,
}

struct Recorded {
    change: Change,
    root: RawText,
    real: RawText,
    rules: String,
}

impl Engine {
    /// Returns the unacknowledged changes of a consumer without consuming
    /// them; only `ack` moves its position.
    pub fn changes(&self, consumer: &str, limit: i64) -> Result<Page> {
        let Position { acked, expired } = self.enter(consumer)?;
        let limit = usize::try_from(limit)
            .map_err(|_| Error::Malformed("The limit must not be negative."))?;
        let mut changes = Vec::new();
        // One more than asked for tells that others wait. Hidden ones do not
        // count, so a run of them cannot block later ones.
        let page = (limit as i64).saturating_add(1);
        self.visit_after(acked.unwrap_or(0).max(expired), page, &mut |_, change| {
            changes.extend(change);
            changes.len() <= limit
        })?;
        let more = changes.len() > limit;
        changes.truncate(limit);
        Ok(Page {
            consumer: consumer.to_owned(),
            changes,
            more,
            missed: acked.is_some_and(|acked| acked < expired),
            errors: Vec::new(),
        })
    }

    /// Names the sources with unacknowledged changes recorded after `after`,
    /// and the last change looked at.
    pub fn waiting(&self, consumer: &str, after: i64) -> Result<(BTreeSet<String>, i64)> {
        const PAGE: i64 = 20;
        let Position { acked, expired } = self.enter(consumer)?;
        let mut last = acked.unwrap_or(0).max(expired).max(after);
        let mut sources = BTreeSet::new();
        self.visit_after(last, PAGE, &mut |seq, change| {
            last = seq;
            sources.extend(change.map(|change| change.source));
            true
        })?;
        Ok((sources, last))
    }

    /// Returns where a consumer stands and registers a new one. Registering on
    /// the first read lets a later expiry be reported as missed even if the
    /// consumer never acknowledges anything.
    fn enter(&self, consumer: &str) -> Result<Position> {
        // Expiry depends only on time, so a read without a sync applies it too.
        self.expire()?;
        let position = self.position(consumer)?;
        if position.acked.is_none() {
            self.store.execute(
                "INSERT OR IGNORE INTO consumers(name,acked) VALUES(?,?)",
                params![consumer, position.expired],
            )?;
        }
        Ok(position)
    }

    /// Visits each recorded change in order until `visit` returns false. One
    /// that exclusions hide is visited without its content.
    fn visit_after(
        &self,
        mut after: i64,
        page: i64,
        visit: &mut dyn FnMut(i64, Option<Change>) -> bool,
    ) -> Result<()> {
        let exclude = &self.config.exclude;
        let (places, rules) = (Places::new(exclude), rules(exclude)?);
        loop {
            let rows = self.store.rows(
                "SELECT seq,body,root,real,rules FROM changes WHERE seq>? ORDER BY seq LIMIT ?",
                params![after, page],
                |row| {
                    let seq: i64 = row.get(0)?;
                    let body: String = row.get(1)?;
                    Ok((seq, body, row.get(2)?, row.get(3)?, row.get(4)?))
                },
            )?;
            if rows.is_empty() {
                return Ok(());
            }
            for (seq, body, root, real, recorded_rules) in rows {
                after = seq;
                let recorded = Recorded {
                    change: Change {
                        seq,
                        ..serde_json::from_str(&body)?
                    },
                    root,
                    real,
                    rules: recorded_rules,
                };
                let change = self.show(recorded, exclude, &places, &rules)?;
                if !visit(seq, change) {
                    return Ok(());
                }
            }
        }
    }

    pub fn ack(&self, consumer: &str, seq: i64) -> Result<i64> {
        let Position { acked, expired } = self.position(consumer)?;
        let last = self.store.number(
            "SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name='changes'),0)",
            [],
        )?;
        if !(0..=last).contains(&seq) {
            return Err(Error::UnknownSequence);
        }
        let acked = seq.max(acked.unwrap_or(expired));
        self.store.execute(
            "INSERT INTO consumers(name,acked) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET acked=MAX(acked,excluded.acked)",
            params![consumer, acked],
        )?;
        Ok(acked)
    }

    fn position(&self, consumer: &str) -> Result<Position> {
        if !is_name(consumer) {
            return Err(Error::InvalidConsumer);
        }
        let acked = self.store.rows(
            "SELECT acked FROM consumers WHERE name=?",
            [consumer],
            |row| row.get(0),
        )?;
        Ok(Position {
            acked: acked.first().copied(),
            expired: self.store.expired_through()?,
        })
    }

    pub fn status(&self) -> Result<Status> {
        self.expire()?;
        let sources = self.config.sources.iter().map(|source| {
            let runs = self.store.rows(
                "SELECT last_run,last_error FROM sources WHERE id=? AND last_run<>0",
                [&source.id],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )?;
            let run = runs.into_iter().next();
            let (last_run, error) = run
                .map(|(at, error)| (time::rfc3339(at), error))
                .unwrap_or_default();
            Ok(SourceStatus {
                source: source.id.clone(),
                kind: source.kind,
                last_run,
                error,
            })
        });
        Ok(Status {
            sources: sources.collect::<Result<_>>()?,
            consumers: self.store.rows(
                "SELECT name,acked,(SELECT COUNT(*) FROM changes WHERE seq>MAX(acked,(SELECT CAST(value AS INTEGER) FROM meta WHERE key='expired_through'))) FROM consumers ORDER BY name",
                [],
                |row| {
                    Ok(ConsumerStatus {
                        consumer: row.get(0)?,
                        acked: row.get(1)?,
                        waiting: row.get(2)?,
                    })
                },
            )?,
        })
    }

    /// Applies the current exclusions again, so material excluded after a
    /// change was recorded is not returned. Under exclusions that changed
    /// since, a diff or cut text cannot be checked in full and is withheld.
    fn show(
        &self,
        recorded: Recorded,
        exclude: &Exclude,
        places: &Places,
        rules: &str,
    ) -> Result<Option<Change>> {
        let checked = recorded.rules == rules;
        let change = &recorded.change;
        let hidden = (!checked && (!change.diff.is_empty() || change.truncated))
            || (!change.location.is_empty() && places.cover_resolved(change.location.as_ref()))
            || (change.kind == Kind::Markdown && self.excludes_note(&recorded, exclude, places)?)
            || change.text.as_ref().is_some_and(|t| exclude.covers_text(t))
            || exclude.covers_text(&change.diff)
            || change
                .due
                .as_ref()
                .is_some_and(|due| exclude.covers_text(&due.title));
        if hidden {
            return Ok(None);
        }
        let mut change = recorded.change;
        if change.entries.is_empty() {
            return Ok(Some(change));
        }
        change
            .entries
            .retain(|entry| !covers_entry(exclude, entry) && (checked || !entry.truncated));
        Ok((!change.entries.is_empty()).then_some(change))
    }

    /// Judges the whole current note, because a diff shows only the lines near
    /// an edit and may omit the text that excludes the note. `real` is where
    /// `root` pointed when the change was recorded; the link may point
    /// elsewhere now.
    fn excludes_note(
        &self,
        recorded: &Recorded,
        exclude: &Exclude,
        places: &Places,
    ) -> Result<bool> {
        let Change { source, entity, .. } = &recorded.change;
        for root in [&recorded.root, &recorded.real] {
            let root = paths::from_bytes(root.0.clone());
            if places.cover_resolved(&paths::join(&root, entity)) {
                return Ok(true);
            }
        }
        let bodies: Vec<Option<RawText>> = self.store.rows(
            "SELECT body FROM snapshots WHERE source=? AND entity=?",
            [source, entity],
            |row| row.get(0),
        )?;
        Ok(match bodies.first() {
            None => false,
            Some(None) => true,
            Some(Some(body)) => exclude.covers_text(&json::lossy(&body.0)),
        })
    }
}
