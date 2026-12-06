# S&P 500 constituent data

`sp500.csv` is a reduced extract of the **S&P 500 Companies** dataset:

- Source: https://github.com/datasets/s-and-p-500-companies
- Upstream source: Wikipedia, "List of S&P 500 companies"
- License: Creative Commons Attribution-ShareAlike 4.0 International (CC BY-SA 4.0)
- Snapshot date: 2026-12-06

Only the symbol, security name, GICS sector and GICS sub-industry columns are
embedded. The extract is distributed under the same CC BY-SA 4.0 license.
Constituent membership changes over time; GoTrade uses this snapshot only as a
local scan universe, not as an index-weight calculation.

GoTrade and this data file are not affiliated with or endorsed by S&P Dow Jones
Indices or Wikipedia.
