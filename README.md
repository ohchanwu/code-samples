# 코드 샘플

이 저장소에는 오찬우(GitHub `ohchanwu`)가 만들고 운영하는 두 서비스의 코드 일부를 담았습니다. 두 서비스의 저장소는 비공개이며, 이곳의 파일은 아래 `원본과 범위`에 적은 커밋의 소스를 복사한 것입니다.

## 서비스

- **Jobcron** (https://jobcron.app): 여러 채용 사이트의 공고를 모아 사용자가 정한 조건에 따라 점수를 매기는 서비스입니다. jobcron.app에 배포된 베타 단계이며, 계정을 만들려면 액세스 코드가 필요합니다.
- **Cha PT 웹사이트** (https://chaphysicaltherapy.com): 물리치료 클리닉 Cha PT의 웹사이트입니다. 오찬우가 백엔드와 인프라를 단독으로 맡아 배포하고 운영하고 있으며, 온라인 예약 기능은 사이트에 배포되어 있습니다.

## 작업 방식

두 서비스는 AI 에이전트를 활용한 하네스 엔지니어링으로 개발했으며, 오찬우가 작업 흐름과 컨텍스트, 검증 방식을 설계하고 여러 AI 에이전트와 모델이 코드를 작성했습니다.

## 샘플

### Jobcron 공고 수집: robots.txt 확인, 요청 간격, 출처 간 중복 판정, 기본 수집 시각

robots.txt는 `User-agent: *` 그룹의 Disallow와 Allow 규칙을 경로 앞부분과 비교하여 가장 긴 규칙을 따르고, `Pacer`는 요청 시작 사이에 정해진 간격을 두되 대기에서 깨어난 뒤 다시 확인하여 밀린 요청이 한꺼번에 나가지 않게 합니다. 여러 사이트에 올라온 같은 공고는 출처가 다르고, 법인 표기를 뗀 회사명과 근무지가 같으며, 제목 토큰의 Jaccard 유사도가 0.7 이상일 때만 중복으로 판정합니다. 잘못 합친 공고는 사용자에게 계속 숨겨지므로 판정 기준을 보수적으로 잡았으며, 하루 한 번 수집하는 기본 시각은 05:00입니다.

- `jobcron/internal/scraper/robots.go`
- `jobcron/internal/pacing/pacing.go`
- `jobcron/internal/scoring/dedup.go`
- `jobcron/internal/config/config.go` (발췌, 원본 18행)

### Jobcron 사용자별 점수 계산과 점수순 정렬

`Score`는 먼저 제외 키워드와 학력 조건을 확인하여 해당하는 공고를 제외하고, 나머지 공고에는 기술 스택, 경력, 근무지, 연봉, 직군, AI 분석 항목의 점수를 항목별 사유와 함께 더해 총점을 만듭니다. 총점에는 상한과 하한이 없으며, 기준 점수에 못 미치면 그 사유를 함께 기록합니다. 공고 목록의 `?sort=score`는 날짜별로 묶인 목록을 하나로 합쳐 총점이 높은 순으로 정렬합니다.

- `jobcron/internal/scoring/engine.go`
- `jobcron/internal/server/postings.go` (발췌, 원본 63-95행)

### Jobcron 근거 문장 선택 (top-p)

조건 평가가 끝나면 공고의 문장마다 `#k` 번호를 붙여 보내고, AI 모델에게 평가의 주된 근거가 된 문장의 번호를 고르게 합니다. 프로그램은 선택지별 확률을 높은 순으로 더해 top-p의 P = 0.7에 이를 때까지(최대 5문장) 문장을 고르고, 그 번호를 저장해 둔 문장 분할에서 찾아 보여 주므로 근거로 표시되는 문장은 항상 공고 원문의 한 문장입니다. 확률을 읽을 수 없는 응답이면 모델이 고른 문장 하나만 사용합니다.

- `jobcron/internal/ai/jev_evidence.go`

### Cha PT 온라인 예약 가능 여부 판단과 503 응답

`GET /api/online-booking/config`는 공개 스위치와 결제 설정을 확인한 뒤 직원용 캘린더의 오늘 스냅샷으로 예약 가능 여부를 한 번 판단하며, 스위치가 켜져 있어도 데이터가 오래되었거나 평일 점심시간이 빠져 있으면 예약을 열지 않습니다. 예약할 수 없으면 503과 `request_url: "/book"`을 응답하여 예약 요청 양식과 전화 연락이 대신 쓰이게 합니다. 직원 화면의 `WebsiteStatus`는 같은 판단을 그대로 사용하며, 키나 요금, 환자 정보 같은 값은 담지 않습니다.

- `cha-pt/internal/onlinebooking/status.go`
- `cha-pt/internal/onlinebooking/http.go` (발췌, 원본 26-30행, 77-99행)

### Cha PT 사람 방문자만 세는 자체 분석

user agent가 비어 있거나 crawler-user-agents 목록의 패턴 또는 기존 스크립트 클라이언트 검사에 걸리면 자동화 클라이언트로 판정하며, 패턴은 프로세스가 시작할 때 한 번만 컴파일합니다. 클라우드 호스팅 사업자의 ASN(PeeringDB 기록 기준)에서 온 이벤트는 `data_center`로 분류하되, iCloud Private Relay가 쓰는 Cloudflare, Akamai, Fastly와 일반 사용자 트래픽이 지나는 Google의 ASN은 일부러 넣지 않았습니다. 집계는 `browser`로 분류된 page_view, engagement, key_event 행만 세고, engagement나 key_event가 있거나 page_view가 2회 이상인 세션을 참여 세션으로 보아 참여율을 계산하며, 이탈률은 100%에서 참여율을 뺀 값입니다.

- `cha-pt/internal/analytics/automated_clients.go`
- `cha-pt/internal/analytics/data_center.go`
- `cha-pt/internal/analytics/human.go` (발췌, 원본 67-248행)

### Cha PT WebPT 스냅샷 수신부 (웹사이트 쪽)

웹사이트가 WebPT 예약 보고서의 CSV 스냅샷을 `PUT` 요청으로 받는 `Put` 함수와, 스냅샷의 생성 시각을 검사하는 `eligible` 함수입니다. 전용 인증을 통과하기 전에는 본문을 읽지 않고, 한 번에 한 요청만 받으며, `text/csv` 형식과 본문 크기 한도, 수신 시간 제한을 확인합니다. 이 발췌의 파일 저장 경로에서는 같은 ID로 같은 내용이 다시 오면 200, 다른 내용이 오면 409로 응답하고, `eligible`은 미래 시각이거나 오래되었거나 마지막으로 받은 스냅샷보다 늦지 않은 스냅샷을 409로 거부합니다(SQL 저장 경로인 `putSQL`은 포함하지 않았습니다).

- `cha-pt/internal/webpt/service.go` (발췌, 원본 98-251행)

## 원본과 범위

- Jobcron: 커밋 `79e01d6721c6ce544a7106df4fb3f78a7aee3df2` (2026-11-27)
- Cha PT 웹사이트: 커밋 `46fdc1731cc81c0cfc8990858f2893975d1fc649` (2026-12-03)
- 전체 파일은 원본을 바꾸지 않고 그대로 복사했습니다.
- 발췌 파일은 맨 위 두 줄의 주석에 원본 파일과 커밋을 적었고, 각 블록 머리의 `// ---- 원본 A-B행 ----`에 원본 행 번호를 남겼습니다. 블록 안의 행은 원본과 같습니다.
- 테스트 파일과 저장소의 나머지 코드는 넣지 않았으므로, 이 파일만으로는 빌드되지 않습니다.
- `cha-pt/internal/analytics/automated_clients.go`는 crawler-user-agents 목록(https://github.com/monperrus/crawler-user-agents, MIT License)을 `go:embed`로 포함하지만, 그 목록은 이 저장소에 들어 있지 않습니다.

## 라이선스

이 저장소의 파일에는 어떤 라이선스도 부여하지 않으며, 자세한 내용은 `NOTICE`에 있습니다.
