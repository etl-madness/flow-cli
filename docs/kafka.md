# Kafka Node Reference

The `<kafka>` node reads a bounded batch from a Kafka topic or publishes messages to a topic. It supports Kafka consumer groups, non-committing peeks or groupless direct reads (`commit_offsets="false"`), clean empty-poll timeouts (`idle_timeout`), and an idempotent producer for writes.

## Attributes

| Attribute | Description |
| --- | --- |
| `id` | Optional node ID. Flow generates `kafka_N` when omitted. |
| `operation` | Required: `read` or `write`. |
| `brokers` | Required comma-separated `host:port` bootstrap addresses. |
| `topic` | Required topic name. |
| `group` | Consumer group for reads. Required when `commit_offsets` is `true` (default); optional when `commit_offsets="false"`. |
| `start_offset` | `earliest` (default) or `latest` when no usable committed offset exists or when `group` is omitted. |
| `commit_offsets` | Commit read offsets on success. Default: `true`; set `false` to peek or replay messages without advancing offsets (read only). |
| `output_variable` | Stores a read batch as a JSON array and also updates `LAST_OUTPUT`. |
| `input_variable` | Supplies a write batch as a JSON array. |
| `db` | Registered database used for database reads or database-backed writes. |
| `target_table` | Existing table receiving one row per read message. |
| `timeout` | Overall operation timeout; reaching `timeout` fails the node. Default: `30s`. |
| `idle_timeout` | Optional read poll wait duration (`<= timeout`). After broker/topic readiness and any group assignment succeed, an empty poll that reaches `idle_timeout` completes cleanly with `0` messages instead of failing. |
| `max_messages` | Maximum messages per execution. Default: `100`; maximum: `10,000`. |
| `max_message_bytes` | Maximum accounted size of one message. Default: `1 MiB`. |
| `max_batch_bytes` | Maximum accounted batch size. Default: `4 MiB`; maximum: `64 MiB`. |
| `tls` | Enables TLS certificate verification. Default: `false`. |
| `tls_ca_file` | Optional PEM CA bundle added to the system roots. |
| `tls_cert_file`, `tls_key_file` | Optional PEM client certificate and key; supply both together. |
| `tls_server_name` | Optional TLS server-name override. |
| `sasl_mechanism` | `PLAIN`, `SCRAM-SHA-256`, or `SCRAM-SHA-512`. SASL requires TLS. |
| `sasl_username`, `sasl_password` | SASL credentials. Store secrets in the registry. |

Broker, topic, group, table, TLS file, and SASL string attributes support `{{VariableName}}` interpolation.

## Variable Round Trip

```xml
<flow>
    <kafka id="publish" operation="write"
           brokers="{{KAFKA_BROKERS}}" topic="{{KAFKA_TOPIC}}"
           input_variable="MESSAGES" />
    <kafka id="consume" operation="read"
           brokers="{{KAFKA_BROKERS}}" topic="{{KAFKA_TOPIC}}"
           group="flow-reader" start_offset="earliest"
           output_variable="RECEIVED_MESSAGES" />
</flow>
```

Variable input and output use JSON arrays of message envelopes:

```json
[
  {
    "topic": "events",
    "partition": 0,
    "offset": 42,
    "timestamp": "2026-12-11T12:00:00Z",
    "key": "a2V5",
    "value": "aGVsbG8=",
    "headers": [{"key": "source", "value": "Zmxvdw=="}]
  }
]
```

Keys, values, and header values are base64-encoded. JSON `null` and `""` are distinct: `null` represents a tombstone for writes, while `""` represents an empty byte string. Headers preserve order and duplicate names. Each write envelope must explicitly include `value`.

## Non-Committing Peek & Clean Empty Poll

Drain available messages with a clean `2s` idle timeout when caught up, or inspect a topic from the beginning without joining a consumer group or committing offsets:

```xml
<flow>
    <kafka id="drain_if_available" operation="read"
           brokers="{{KAFKA_BROKERS}}" topic="events"
           group="flow-reader" idle_timeout="2s" timeout="30s"
           output_variable="AVAILABLE_EVENTS" />
    <kafka id="peek_earliest" operation="read"
           brokers="{{KAFKA_BROKERS}}" topic="events"
           start_offset="earliest" commit_offsets="false"
           idle_timeout="1s" output_variable="PEEKED_EVENTS" />
</flow>
```

## Database Read

Read into a pre-existing table:

```xml
<kafka id="load_events" operation="read"
       brokers="{{KAFKA_BROKERS}}" topic="events"
       group="flow-loader" db="app_db"
       target_table="kafka_events" />
```

The table must already exist. Each message is inserted as one row with the following columns: `topic`, `partition`, `offset`, `timestamp`, `key`, `value`, and `headers`. Use a unique constraint on `(topic, partition, offset)` to detect duplicates. For SQLite:

```sql
CREATE TABLE kafka_events (
    "topic" TEXT NOT NULL,
    "partition" INTEGER NOT NULL,
    "offset" INTEGER NOT NULL,
    "timestamp" TEXT NOT NULL,
    "key" BLOB,
    "value" BLOB,
    "headers" TEXT NOT NULL,
    UNIQUE ("topic", "partition", "offset")
);
```

## Database Write

Publish rows from a `SELECT` query. The query must return `key`, `value`, `headers`, and `timestamp` columns:

```xml
<kafka id="publish_events" operation="write"
       brokers="{{KAFKA_BROKERS}}" topic="events-copy" db="app_db">
    SELECT "key", "value", "headers", "timestamp"
    FROM kafka_events
</kafka>
```

Use least-privilege read-only database permissions for the source. A SELECT can invoke database functions with side effects.

## Authentication

```xml
<kafka id="secure_read" operation="read"
       brokers="{{KAFKA_BROKERS}}" topic="events"
       group="flow-secure-reader" output_variable="EVENTS"
       tls="true" tls_ca_file="certs/ca.pem"
       sasl_mechanism="SCRAM-SHA-512"
       sasl_username="{{KAFKA_USER}}"
       sasl_password="{{KAFKA_PASSWORD}}" />
```

TLS file paths obey Flow's configured working-directory confinement. Supply secrets through the variable registry rather than committing them to XML.

## Delivery and Transactions

- When `commit_offsets` is `true` (default), read offsets are not auto-committed until output is stored or the database transaction commits.
- Variable output is stored before offsets are committed. A later pipeline failure can prevent downstream processing, and the variable is not durable.
- Database output commits offsets after the database transaction commits. Kafka and SQL are not atomic.
- When `commit_offsets="false"`, offsets are never committed: specifying `group` peeks from the group's committed position without advancing it, omitting `group` reads partitions directly from `start_offset`, and enclosing SQL transactions close the consumer immediately after inserting rows.
- When `idle_timeout` is set on a read, Flow verifies broker reachability, topic metadata, and any group assignment under `timeout` first; dead brokers, auth errors, missing topics, and `timeout` expirations still fail the node, while an empty poll cleanly returns `0` messages (`[]` in `output_variable` or `"0"` in `LAST_OUTPUT`).
- A crash or offset-commit failure after SQL commit can cause duplicate delivery. Use idempotent database keys and constraints.
- Publishing inside a database transaction cannot be rolled back if SQL later fails.
- Ordering is guaranteed only within a Kafka partition.
- On success, the message count is stored in `LAST_OUTPUT`.

For runnable examples, see [Kafka variable round trip](examples/kafka/variable-roundtrip.xml), [Kafka to SQLite](examples/kafka/kafka-to-sqlite.xml), and [SQLite to Kafka](examples/kafka/sqlite-to-kafka.xml).
