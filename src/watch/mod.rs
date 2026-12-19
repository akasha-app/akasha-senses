//! Stays up, reads each source when something happened there and tells which
//! sources have changes waiting for a consumer.

mod notices;
mod plan;

use crate::config::{Config, Kind, Source};
use crate::error::Result;
use crate::feed::{Engine, ask};
use notices::{Notice, Notices};
use plan::{Now, Pace, Plan};
use std::convert::Infallible;
use std::path::PathBuf;
use std::sync::mpsc::{self, Receiver, Sender};
use std::thread;
use std::time::{Duration, Instant};

/// How often to look for what gives no notice: an edited configuration, a
/// folder put in the place of another and changes recorded by other commands.
const ROUND: Duration = Duration::from_secs(5);

/// How long the configuration may be unusable, as it is while being edited.
const INVALID_FOR: Duration = Duration::from_secs(5);

pub struct Watch<'a> {
    pub engine: Engine,
    pub consumer: &'a str,
    /// Where Senses writes itself, which is no news.
    pub own: PathBuf,
    /// Reads the configuration anew. Other commands follow an edit at once, and
    /// reading a source by outdated exclusions would store what they exclude.
    pub load: &'a dyn Fn() -> Result<Config>,
    /// Tells that a source has changes waiting, and whether it is urgent.
    pub signal: &'a mut dyn FnMut(&str, bool) -> Result<()>,
}

struct Watched {
    source: Source,
    plan: Plan,
    notices: Notices,
}

impl Watch<'_> {
    /// Returns only when it cannot go on.
    pub fn run(&mut self) -> Result<Infallible> {
        let (mut sender, mut receiver) = mpsc::channel();
        let mut sources = self.sources();
        // Through which change was looked at for a signal.
        let mut examined = 0;
        loop {
            let config = self.load_patiently()?;
            if config != self.engine.config {
                self.engine.config = config;
                // Notices under way refer to sources by their old position.
                (sender, receiver) = mpsc::channel();
                sources = self.sources();
                examined = 0;
            }
            for watched in &mut sources {
                if watched.notices.are_outdated(&watched.source) {
                    watched.plan.notice(Instant::now());
                }
            }
            if let Some(at) = next_ready(&sources)
                && !self.read(at, &mut sources[at], &sender)?
            {
                continue;
            }
            examined = self.signal_waiting(examined)?;
            wait(&mut sources, &receiver);
        }
    }

    fn sources(&self) -> Vec<Watched> {
        let sources = self.engine.config.sources.iter();
        sources
            .map(|source| Watched {
                source: source.clone(),
                plan: Plan::new(Pace::of(source)),
                notices: Notices::default(),
            })
            .collect()
    }

    fn load_patiently(&self) -> Result<Config> {
        let started = Instant::now();
        loop {
            match (self.load)() {
                Err(_) if started.elapsed() < INVALID_FOR => {
                    thread::sleep(Duration::from_millis(200));
                }
                result => return result,
            }
        }
    }

    /// Returns false, having read nothing, when the configuration changed.
    fn read(&self, at: usize, watched: &mut Watched, sender: &Sender<Notice>) -> Result<bool> {
        let Watched {
            source,
            plan,
            notices,
        } = watched;
        // Notices come first, so that nothing can happen between reading the
        // source and being told of it.
        notices.renew(source, at, &self.own, sender);
        // An agent may keep its session open while it writes, which macOS
        // announces only when the file is closed.
        let announced = notices.are_complete() && source.kind == Kind::Markdown;
        plan.start(Now::get(), announced);
        let asked = ask(&[source]);
        let lock = self.engine.store.lock_sync()?;
        // It may have changed while another command held the lock.
        if (self.load)().ok().as_ref() != Some(&self.engine.config) {
            plan.notice(Instant::now());
            return Ok(false);
        }
        let started = Now::get();
        let results = self.engine.sync_locked(&lock, &[source], asked)?;
        plan.finish(
            started,
            Now::get(),
            results.first().and_then(|result| result.next),
        );
        Ok(true)
    }

    fn signal_waiting(&mut self, examined: i64) -> Result<i64> {
        let (waiting, examined) = self.engine.waiting(self.consumer, examined)?;
        let mut signals: Vec<_> = waiting
            .iter()
            .map(|id| {
                let mut sources = self.engine.config.sources.iter();
                (id, sources.any(|source| source.id == *id && source.urgent))
            })
            .collect();
        signals.sort_by_key(|&(_, urgent)| !urgent);
        for (id, urgent) in signals {
            (self.signal)(id, urgent)?;
        }
        Ok(examined)
    }
}

/// Finds a source to read now, an urgent one first.
fn next_ready(sources: &[Watched]) -> Option<usize> {
    let now = Now::get();
    let ready = |&at: &usize| sources[at].plan.wait(now).is_zero();
    (0..sources.len())
        .filter(ready)
        .min_by_key(|&at| !sources[at].source.urgent)
}

/// Takes notices until a source is to be read or a round is over.
fn wait(sources: &mut [Watched], receiver: &Receiver<Notice>) {
    let until = Instant::now() + ROUND;
    loop {
        for Notice { source, at } in receiver.try_iter() {
            sources[source].plan.notice(at);
        }
        let now = Now::get();
        let round = until.saturating_duration_since(now.steady);
        let waits = sources.iter().map(|watched| watched.plan.wait(now));
        let wait = waits.fold(round, Duration::min);
        if wait.is_zero() {
            return;
        }
        if let Ok(Notice { source, at }) = receiver.recv_timeout(wait) {
            sources[source].plan.notice(at);
        }
    }
}

impl Pace {
    fn of(source: &Source) -> Self {
        match (source.kind, source.urgent) {
            (Kind::Task, _) => Self::ASKED,
            (_, true) => Self::URGENT,
            (_, false) => Self::CALM,
        }
    }
}
