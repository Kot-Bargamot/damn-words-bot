# Product backlog

Planned product work. Code-level refactoring lives in docs/REFACTORING.md.


## Exercise generation

- The bot first generates the exercise in English internally, so the English sentence is natural. Then it produces the Russian version from it and shows that to the learner. The learner answers in English. This avoids unnatural English that comes from translating a Russian sentence.


## Card matching rules

- When a card is saved, mark which parts are required and which are optional. Do not hardcode verbatim reproduction of the card text.
- Optional parts: prepositions, number (singular or plural), verb form and tense. A different value in these parts is not an error by itself.
- Required parts: the key words of the card. The learner must use the key word itself. Replacing it with a synonym does not count as a correct answer.
- Update the evaluation prompt, the JSON schema and the validator together when this is implemented (see the LLM Code rules).


## English interface

- Switch the bot interface to English, including the README.
- Rename the *_ru fields (meaning_ru, feedback_ru, explanation_ru, clarification_question_ru) consistently across schema, domain and prompts, with a database migration.


## Reliability

- Stable IDs for grammar points.
- Automatic backup before migrations: when OpenStore finds pending migrations on an existing database, create a consistent copy with VACUUM INTO in a backups directory on the same volume, and abort the migration if the copy fails. Keep the backups.
- Backup rotation: limit how many pre-migration backups are kept. Planned after the move to the server.
- Regular backups of the SQLite database. Planned after the move to the server.


## Training logic

- Repetition history table: date and result of each review.
- 