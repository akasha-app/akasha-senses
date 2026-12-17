# Cortex ingestion and provenance

Senses publishes selected original passages with attribution and evidence
references. Cortex performs memory fragmentation, stores the resulting memories,
creates requested associations and serves recall. No model-written summary is
required between selection and Cortex.

Evidence held at export does not block unrelated selected evidence. Pending
exports remain available to resume when their policy or size restriction is
resolved, including after a restart.

A publication is immutable once prepared for ingestion. Retries preserve the
same operation, destination and Cortex identity. An uncertain result is not
reported as success and does not acquire a new identity to evade a conflict.
Successful registration and completed association processing are distinct facts.
Explicitly deferred association processing is reported as such.

Repeated delivery of an accepted operation does not create another admission
while Cortex retains its receipt history. An operator replacing a destination
must reconcile its identity; Senses cannot detect an unannounced database
replacement from the path alone.

Cortex source references resolve through Senses to permitted original evidence.
Source revisions and removals are historical observations; they do not rewrite
prior publications or automatically retract existing Cortex memory. Policy
revocation stops further use and resolution, but cannot undo prior delivery.
