# Product backlog

Planned product work. Code-level refactoring lives in docs/REFACTORING.md.


## Exercise generation

- The bot first generates the exercise in English internally, so the English sentence is natural. Then it produces the Russian version from it and shows that to the learner. The learner answers in English. This avoids unnatural English that comes from translating a Russian sentence.


## Card matching rules

- When a card is saved, mark which parts are required and which are optional. Do not hardcode verbatim reproduction of the card text.
- Optional parts: prepositions, number (singular or plural), verb form and tense. A different value in these parts is not an error by itself.
- Required parts: the key words of the card. The learner must use the key word itself. Replacing it with a synonym does not count as a correct answer.
- Update the evaluation prompt, the JSON schema and the validator together when this is implemented (see the LLM Code rules).


## Card view

- Simplify the "view" card of an added phrase: show only the phrase with its translation and the example sentence. Remove the "(example composed by the model)" marker and the "Source: message" link.
- Now: `specify — уточнять, указывать` / `› Please specify the deadline. (пример составлен моделью)` / `Источник: сообщение`.
- Wanted: `specify — уточнять, указывать` / `› Please specify the deadline.`


## Reliability

- Stable IDs for grammar points.
- Regular backups of the SQLite database. Planned after the move to the server.


## Training logic

- Repetition history table: date and result of each review.
