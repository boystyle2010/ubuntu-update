# GitHub Workflows — why is this folder not named `.github`?

GitHub Actions **requires** workflows to live in `.github/workflows/`
(a folder starting with a `.`).

But on a Mac, folders starting with `.` are hidden in Finder, so
in this ZIP the workflows live here under a name without a leading dot:

```
github-workflows/
├── build.yml                  # multi-arch build amd64 + arm64
├── release.yml                # manual release, asks for the version number
├── check-base-images.yml      # weekly base-image check, bot auto-commits to main
```

**Before pushing to GitHub, rename this folder to `.github`:**

```bash
# In the repo root (add a leading dot in 2 places):
mv github-workflows .github
mv gitignore .gitignore
git add .github .gitignore
git commit -m "chore: add GitHub Actions workflows"
git push
```

After the rename, GitHub will automatically pick up the 3 workflows in the Actions tab.
Without the rename the workflows will not run — that's a GitHub rule, not
a problem with the files.
