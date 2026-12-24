# ビルドコンテキストはリポジトリのルートにする（make app-image、make gke-image）。
# ビルドの段は手元のアーキテクチャで動かし、Go のクロスコンパイルで対象のアーキテクチャのバイナリを作る。
# Mac（arm64）から GKE（amd64）向けのイメージを、エミュレーションなしで作るため。
FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/server /server
ENTRYPOINT ["/server"]
