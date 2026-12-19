use super::fixture::{Fixture, NOTES, one};
use akasha_senses::error::Error;

fn with_empty_notes(config: &str) -> Fixture {
    let f = Fixture::new(config);
    f.mkdir("notes");
    f.sync();
    f
}

#[test]
fn reading_does_not_consume_changes() {
    let f = with_empty_notes(NOTES);
    f.write("notes/a.md", "a\n");
    f.write("notes/b.md", "b\n");
    f.sync();
    let first = f.changes("default").changes;
    assert_eq!(first.len(), 2);
    assert_eq!(f.changes("default").changes, first);

    assert_eq!(f.ack("default", first[0].seq), Ok(first[0].seq));
    assert_eq!(f.changes("default").changes, first[1..]);
    assert_eq!(f.changes("nightly").changes, first);
}

#[test]
fn a_lower_acknowledgement_does_not_move_the_position_back() {
    let f = with_empty_notes(NOTES);
    f.write("notes/a.md", "a\n");
    f.sync();
    assert_eq!(f.ack("default", 1), Ok(1));
    assert_eq!(f.ack("default", 0), Ok(1));
}

#[test]
fn unrecorded_sequences_and_invalid_names_fail() {
    let f = with_empty_notes(NOTES);
    assert_eq!(f.ack("default", 1), Err(Error::UnknownSequence));
    assert_eq!(f.ack("default", -1), Err(Error::UnknownSequence));
    for name in ["Bad Name", "", "-a", "a\n"] {
        assert_eq!(f.page(name, 10), Err(Error::InvalidConsumer), "{name:?}");
    }
}

#[test]
fn a_page_holds_the_limit_and_tells_that_more_wait() {
    let f = with_empty_notes(NOTES);
    f.write("notes/a.md", "a\n");
    f.write("notes/b.md", "b\n");
    f.sync();
    let page = f.page("default", 1).unwrap();
    assert!(page.more);
    assert_eq!(one(page.changes).entity, "a.md");
    assert!(!f.page("default", 2).unwrap().more);
    assert_eq!(f.page("default", i64::MAX).unwrap().changes.len(), 2);
}

#[test]
fn expired_changes_are_reported_as_missed() {
    let mut f = with_empty_notes(NOTES);
    f.ack("default", 0).unwrap();
    f.write("notes/a.md", "a\n");
    f.sync();
    f.pass_days(15);
    f.write("notes/b.md", "b\n");
    f.sync();
    let page = f.changes("default");
    assert!(page.missed);
    assert_eq!(one(page.changes).entity, "b.md");
    assert!(!f.changes("fresh").missed);
}

#[test]
fn a_consumer_that_read_but_never_acknowledged_is_told_of_expiry() {
    let mut f = with_empty_notes(NOTES);
    f.write("notes/a.md", "a\n");
    f.sync();
    one(f.changes("nightly").changes);
    f.pass_days(15);
    f.sync();
    assert!(f.changes("nightly").missed);
}

#[test]
fn reading_without_a_sync_still_expires_old_changes() {
    let mut f = with_empty_notes(NOTES);
    f.ack("default", 0).unwrap();
    f.write("notes/a.md", "a\n");
    f.sync();
    f.pass_days(15);
    let page = f.changes("default");
    assert!(page.missed);
    assert_eq!(page.changes, []);
}

#[test]
fn a_very_long_retention_keeps_changes() {
    let f = with_empty_notes(
        &NOTES.replace(r#""version":1"#, r#""version":1,"retention_days":150000"#),
    );
    f.write("notes/a.md", "a\n");
    f.sync();
    one(f.changes("default").changes);
}

#[test]
fn status_reports_sources_and_waiting_changes() {
    let f = with_empty_notes(NOTES);
    f.ack("default", 0).unwrap();
    f.write("notes/a.md", "a\n");
    f.sync();
    let status = f.status();
    assert_eq!(status.sources[0].last_run, "2026-12-18T09:00:00Z");
    assert_eq!(
        (status.consumers[0].acked, status.consumers[0].waiting),
        (0, 1)
    );
}
