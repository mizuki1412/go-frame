@echo off
setlocal enabledelayedexpansion

rem Create a release tag and push it to the github remote.
rem Usage: new-tag.bat [tag]
rem   Without a tag argument, bump the patch number of the latest tag
rem   (e.g. v1.0.0 -> v1.0.1).
rem NOTE: keep this file ASCII-only; cmd parses .bat with the system
rem       codepage before any chcp takes effect.

cd /d "%~dp0"

set "REMOTE=github"
set "TAG=%~1"

rem Working tree must be clean so uncommitted changes are not released by accident.
for /f "delims=" %%i in ('git status --porcelain') do (
    echo [ERROR] Working tree has uncommitted changes. Commit or stash them first.
    exit /b 1
)

if not defined TAG (
        set "LAST="
        rem Do not put "=" inside a for /f command: cmd mangles such arguments.
        for /f "delims=" %%i in ('git tag --sort=-v:refname') do if not defined LAST set "LAST=%%i"
    if not defined LAST (
        set "TAG=v1.0.0"
    ) else (
        set "VER=!LAST:v=!"
        for /f "tokens=1,2,3 delims=." %%a in ("!VER!") do (
            set "MAJ=%%a"
            set "MIN=%%b"
            set "PAT=%%c"
        )
        if not defined PAT set "PAT=0"
        set /a NEXT=!PAT!+1
        set "TAG=v!MAJ!.!MIN!.!NEXT!"
    )
)

git rev-parse -q --verify "refs/tags/%TAG%" >nul 2>&1
if not errorlevel 1 (
    echo [ERROR] Tag %TAG% already exists.
    exit /b 1
)

echo [INFO] Creating tag: %TAG%
git tag -a "%TAG%" -m "%TAG%"
if errorlevel 1 exit /b 1

echo [INFO] Pushing tag to remote %REMOTE% ...
git push %REMOTE% "refs/tags/%TAG%"
if errorlevel 1 (
    git tag -d "%TAG%" >nul
    echo [ERROR] Push failed, deleted local tag %TAG%.
    exit /b 1
)

echo [OK] Created and pushed %TAG% to %REMOTE%.
endlocal
