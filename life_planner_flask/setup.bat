@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

echo [1/4] Checking Python...
where py >nul 2>nul && (set PY=py) || (set PY=python)
%PY% --version || (echo Python not found. Install Python 3.10+ and tick "Add to PATH". & pause & exit /b 1)

echo [2/4] Creating virtual environment...
if not exist venv %PY% -m venv venv

echo [3/4] Installing packages from Runflare mirror...
call venv\Scripts\activate.bat
python -m pip install --upgrade pip -i https://mirror-pypi.runflare.com/simple
pip install -r requirements.txt -i https://mirror-pypi.runflare.com/simple
if errorlevel 1 (
  echo Runflare mirror failed, trying official PyPI...
  pip install -r requirements.txt
)

echo [4/4] Starting site on http://127.0.0.1:5000
start "" http://127.0.0.1:5000
python app.py
pause
