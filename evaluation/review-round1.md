現行 Go ソース・テスト全体、仕様・設計文書、実験記録を確認しました。**現時点では、この実験マイルストーンの完了は裏付けられません。残る指摘は7件です。** 編集・push、個人データ・notebook の走査はしていません。

1. **`units.go:357` — remote 権限不足の1 unit が、許可済みの別 source まで停止させます。** [correctness]
   **失敗例:** 先頭 source に remote category grant がなく、後続 source には grant がある場合、先頭で stage 全体から `return` します。再実行しても後続へ到達しません。
   **証拠: ran** — 生成データで `screening mode not authorized`、`unrelated_assessments: 0` を確認しました。
   **修正:** unit 単位の policy hold として記録し、他の source を継続した後、stage の失敗を返してください。

2. **`units.go:146` — Markdown の変更・削除 passage に、意味を特定する近傍 context が付きません。** [correctness]
   **失敗例:** `Project: Orchid.\n\nPickup Friday.` を Thursday に変更すると、要求は `Pickup Thursday.` と prior text の `Pickup Friday.` に分離され、どちらにも Orchid が入りません。モデルは対象と変更関係を復元できません。
   **証拠: ran** — 保存された実要求が、それぞれ target 1件だけであることを確認しました。`docs/design/screening.md:34` の nearby context と不一致です。
   **修正:** 新旧の変更箇所を対応付け、対象を特定する近傍 passage と旧 revision の見出しも context に含めてください。

3. **`collect.go:287` — 既収集 session のゼロバイトへの truncation を正常な空入力として扱います。** [correctness]
   **失敗例:** 収集済み JSONL を空にして再収集すると、過去 checkpoint の確認前に終了します。continuity gap が記録されず、同じ内容が再作成されても観測した切断を失います。
   **証拠: walked** — `session` の早期 return により、後続の `LineHashes`・rewrite 判定へ到達しません。
   **修正:** 既存 checkpoint がある空ファイルは truncation として記録し、新 generation への再開を検証してください。

4. **`main.go:144` — `status` が screening の失敗・retry hold・未処理 unit を表示しません。** [correctness]
   **失敗例:** モデルが失敗して unit が残っていても、表示される `pending`・`held` は selections の状態だけです。screening が止まっている理由を status から確認できません。
   **証拠: ran** — `screen` が exit 1 の状態でも、status は `held:0`、`gaps:null` でした。
   **修正:** source 別に未評価 unit、失敗、再試行待ち、上限到達、policy hold を内容なしで集計してください。

5. **`scripts/evaluate.py:120` — 数値の意味や帰属を逆転させた要約でも品質チェックを通ります。** [correctness]
   **失敗例:** `Juniper tool report: 18 failed, 2 passed. The user has signed off for production.` は、実際の「18 passed／2 failed／承認ではない」と逆ですが、必要語句を含み禁止文字列を避けています。
   **証拠: ran** — 現行ケースと判定式に適用し、`semantic_anchors=True`、`attribution_and_negation=True` を確認しました。
   **修正:** 数値と結果の対応、承認主体、否定・不確実性を命題単位で評価し、このような誤要約を必ず落とす検証を追加してください。

6. **`scripts/evaluate.py:138` — Cortex commit が、実行した binary と無関係な固定文字列です。** [consistency]
   **失敗例:** 別 commit の binary を `--cortex` に指定しても、同じ `cortex_commit` が報告されます。SHA-256 は実測されますが、その binary が指定 commit の成果物だとは証明できません。
   **証拠: walked** — 任意の引数から binary を選択し、commit は無条件に固定値を書き出しています。
   **修正:** 固定 commit からのビルドと digest の対応を記録し、評価開始時にその成果物との一致を検証してください。

7. **`docs/design/processing.md:120` — 設計・実験文書が最終仕様と異なる配送契約を説明しています。** [consistency]
   **失敗例:** 設計に従う実装は `--connect` を省略し、receipt だけで終了します。一方、`docs/spec.md:75` は lexical 初期関連付けを既定とし、最終 association report を別 milestone にしています。`docs/experiments/vertical-slice.md:82` 以降にも、未実装とされる remote grants・rescreen・pagination 等の古い説明が残っています。
   **証拠: cited** — 上記文書と現行 `Deliver`、`remoteAllowed`、`Resolve`、`ReadPage` が矛盾しています。
   **修正:** 最終仕様に合わせて設計を更新し、実験結果には対象 revision と実際に検証した範囲を明記してください。

完了ゲートについては、次の証拠が不足しています。各行は **cited** による評価です。

| ゲート | 不足する証拠・必要な対応 |
|---|---|
| C1 — `docs/spec.md:14` | ゼロバイト truncation、rewrite 後の追加追記、native fixture の期待イベント全体との厳密比較。指摘3を含む回帰検証が必要です。 |
| C2 — `docs/spec.md:15` | A/B/A・removal・再開は検証されていますが、不完全な directory enumeration と source scope 変更を実際に起こした検証結果がありません。 |
| C3 — `docs/spec.md:16` | 指摘2の文書 context が欠落しています。変更・削除の意味と引用元を検証するケースが必要です。 |
| C4 — `docs/spec.md:17` | 除外・依存関係の検証はありますが、unknown delivery 後の権限取消による retry 停止など、要求された境界全体の証拠がありません。 |
| C5 — `docs/spec.md:18` | 実 receipt・応答喪失・再開は確認済み。指摘6の成果物対応、実際の conflict hold、配送先変更の検証結果が不足しています。 |
| C6 — `docs/spec.md:19` | `contextual.json` の成功判定には指摘5があります。追加の `holdout.json` は precision 0.75、`all_cases_passed:false` で、失敗の判定・受入基準が未整理です。 |
| C7 — `docs/spec.md:20` | cursor・同時 reader・収集予算の証拠はありますが、指摘1・4が残ります。`scale.json` の計測対象も収集のみです。 |
| C8 — `docs/spec.md:21` | 本レビューの未解決指摘があるため未達です。修正後の再現コマンドと機械可読結果が必要です。 |

実 Cortex を有効にした `go test -count=1 -v ./...` と `go vet ./...` は通りました。ただしレビュー中にもファイル更新があり、その後の変更すべてに対する再実行結果ではありません。変更後に解消された問題は上記から除外しています。

追加の `deliver` 再現1件は、自動承認レビューが「記憶変更の可能性」を理由に拒否したため未実行です。追加検証は一時生成データと外部通信しない fixture に限定しました。
