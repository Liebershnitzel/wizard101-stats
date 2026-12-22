# Object XML Serialization (DMLRecord)

KingsIsle serializes game objects as XML with a `Class`/`RECORD`/`TYPE` scheme —
the **same schema used on the wire** (`MSG_RAWRECORD`, `MSG_CUSTOMRECORD`,
`MSG_CUSTOMDICT` carry DMLRecords).

## Shape (seen in `ActionList.xml`, `config.xml`, `CharacterRegistry/*.xml`, `*Messages.xml`)

```xml
<Objects>
  <Class Name="class ActionList">
    <m_fieldName TYPE="INT">123</m_fieldName>
    <m_listField>GID:84128</m_listField>       <!-- repeated element = list -->
    <m_subObj>
      <Class Name="class Child">...</Class>
    </m_subObj>
  </Class>
</Objects>
```

- Element name = member name (`m_` prefix = serialized field)
- `TYPE` attr: `STR WSTR INT UINT BYT UBYT USHRT FLT DBL GID BOOL` (+ `NOXFER="TRUE"` marks non-wire fields)
- `GID:####` = global object id reference
- `_TableList`/`RECORD` = table-of-records layout (config.xml)

## Wire correspondence

`*Messages.xml` files declare each message as a RECORD with typed fields —
e.g. `MSG_CLIENTMOVE { Direction UBYT; LocationX USHRT; LocationY USHRT;
LocationZ USHRT; ZoneCounter UBYT }`. The binary-side copy is the same DMLRecord
serialized binary-style; `MSG_CUSTOMDICT` even defines dynamic record schemas
on the fly.

## Where used

| File | Use |
|---|---|
| `config.xml`, `preferences.xml`, `defaultconfig.xml` | settings tables |
| `CharacterRegistry/*.xml` | per-character state (`m_finishedTips` GID list) |
| `ActionList.xml`, `ActionGroups.xml` | combat action definitions |
| `InputBindings.xml`, `LocalInputBindings.xml` | input map |
| `*Messages.xml` | protocol contracts |
| `Mob-WorldData.xml`, `HousingObject*.xml` (in wads) | object databases |
| `*.col.xml` (in wads) | collision meshes |

## Class-name mapping

`Class Name="class X"` ↔ RTTI `.?AVX@@` ↔ `-X` dump output. `-X <file>` writes
the full registered-class schema — generate it once for the authoritative
member list of every class.
