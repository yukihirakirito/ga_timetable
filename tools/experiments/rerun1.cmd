@echo off
rem Luot chay lai 1 cua M6 (quy tac nhiem may cham, docs/plan-m6.md). Log: tools\experiments\results\rerun1.log
cd /d D:\project\ga_timetable-g7
set PYTHONIOENCODING=utf-8
set "PATH=C:\Program Files\Git\cmd;%PATH%"
echo === rerun1 bat dau %date% %time% >> tools\experiments\results\rerun1.log
uv run --project solver python tools\experiments\run.py exp1 --rerun 1 --datasets medium --seeds 1-6 >> tools\experiments\results\rerun1.log 2>&1
echo === rerun1 xong %date% %time%, ma thoat %errorlevel% >> tools\experiments\results\rerun1.log
