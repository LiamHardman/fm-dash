# FM27 save format: ethnicity, skin and hair

Where an FM27 `.fm` save keeps what a person looks like. The importer reads it in
`src/utils/fmSave/appearance.js`, for the prompts of dynamic card images
(`src/api/player_images.go`).

The bytes are in the person block of `game_db`, just after the birth date that
`src/utils/fmSave/persons.js` already finds:

```text
birth +0   u16 day, u16 year
      +5   u8  ethnicity     0..10
      +6   u8  hair colour   1..18
      +7   u8  hair length   0..4
      +8   u8  skin tone     0..20, 0 is the lightest
      +14  u16 nation id
```

| Value | Ethnicity | Hair length |
|---|---|---|
| 0 | Northern European | Cropped |
| 1 | Mediterranean/Hispanic | Short |
| 2 | North African/Middle Eastern | Medium |
| 3 | African/Caribbean | Long |
| 4 | Asian (South and Central) | Bald |
| 5 | South East Asian | |
| 6 | Pacific Islander | |
| 7 | Native American | |
| 8 | Native Australian | |
| 9 | Mixed Race | |
| 10 | East Asian | |

| Hair colour | Value |
|---|---|
| Blonde | 1, 7 (light), 8 (dark) |
| Brown | 2, 9 (light), 10, 3, 11 (dark), 12 (very dark) |
| Black | 5, 15, 16 (jet) |
| Red | 4, 13 (ginger), 14 (auburn) |
| Grey | 6, 17 (light), 18 (dark) |

## How it was checked

- All four bytes stay on their scales for every person decoded in four saves: 27.0.0 (two), 27.2.0
  and 27.2.1, between 105,000 and 235,000 players each, in game years 2027 to 2057.
- Ethnicity follows nationality, and known players match: Haaland 0, Pedri 1, Hakimi 2, Saka 3,
  Mitoma 10, Vinícius Júnior 9.
- Hair length: Cucurella and Alisson 3, Kanté and Malen 4, Dimarco and Lobotka 0.
- Hair colour: Haaland and Højlund 7, Sargent and O'Brien 4, Mbappé 15.

## What is less certain

- The shade within a colour family is a reading of known players, not a list from the game. The
  grey codes (6, 17, 18) rest on the fewest: they are rare, and some young generated players have
  them.
- The game's own data can differ from real life, and stays what it was when a player dyes their
  hair.
- The bytes at +4 and +9 to +13 are not decoded. Some of them may be facial hair or a hair style.

A byte outside its scale means that the layout has moved. The player then has no appearance, rather
than a wrong one, and the prompt leaves it out.
