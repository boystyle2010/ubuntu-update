# GitHub Workflows — vì sao thư mục này không tên `.github`?

GitHub Actions **bắt buộc** workflow phải nằm trong `.github/workflows/`
(thư mục bắt đầu bằng dấu `.`).

Nhưng trên máy Mac, thư mục bắt đầu bằng `.` sẽ bị ẩn trong Finder, nên
trong ZIP này mình để workflow ở đây với tên không dấu chấm:

```
github-workflows/
├── build.yml                  # build đa kiến trúc amd64 + arm64
├── release.yml                # release chạy tay, hỏi số version
├── check-base-images.yml      # check base image hàng tuần, mở PR
└── dependabot.yml             # check Docker / Go module / Actions hàng tuần
```

**Trước khi push lên GitHub, đổi tên thư mục này thành `.github`:**

```bash
# Trong thư mục gốc của repo (thêm dấu chấm vào 2 chỗ này):
mv github-workflows .github
mv gitignore .gitignore
# (file dependabot.yml cũng nằm trong .github là đúng)
git add .github .gitignore
git commit -m "chore: add GitHub Actions workflows"
git push
```

Sau khi đổi tên, GitHub sẽ tự nhận 3 workflow trong tab Actions.
Không đổi tên thì workflow không chạy — đó là quy định của GitHub, không
phải lỗi của file.
