@echo off
rem Chạy M6 qua đêm: exp1 rồi exp2, tách khỏi phiên Claude. Log: tools\experiments\results\overnight.log
rem run.py goi git de ghi commit vao moi ket qua; tien trinh chay nen khong co Git trong PATH nen phai them o day.
rem Duong dan tren la cua may chay do (D:\project\ga_timetable-g7); may khac thi sua dong cd.
cd /d D:\project\ga_timetable-g7
set PYTHONIOENCODING=utf-8
set "PATH=C:\Program Files\Git\cmd;%PATH%"
where git >> tools\experiments\results\overnight.log 2>&1
echo === exp1 bat dau %date% %time% >> tools\experiments\results\overnight.log
uv run --project solver python tools\experiments\run.py exp1 >> tools\experiments\results\overnight.log 2>&1
echo === exp1 xong %date% %time%, ma thoat %errorlevel% >> tools\experiments\results\overnight.log
uv run --project solver python tools\experiments\run.py exp2 >> tools\experiments\results\overnight.log 2>&1
echo === exp2 xong %date% %time%, ma thoat %errorlevel% >> tools\experiments\results\overnight.log
