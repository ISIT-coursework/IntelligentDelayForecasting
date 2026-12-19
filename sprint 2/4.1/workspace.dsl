workspace "Контроль грузовых перевозок — backend" "Общая архитектура проекта с акцентом на Go API, операционные данные, события и интеграции. L1, L2 и компоненты Go API L3." {
    !impliedRelationships false

    model {
        dispatcher = person "Диспетчер" "Контролирует рейсы и точки, рассматривает риск и регламенты, подтверждает действия и проверяет результат."
        analyst = person "Аналитик" "Загружает и актуализирует регламенты, анализирует перевозки и качество прогнозов."

        tms = softwareSystem "Система учёта перевозок — TMS" "Предоставляет планы, точки и факты; принимает поддерживаемые запросы изменения плана и переноса приёмки." {
            tags "External"
        }
        telematics = softwareSystem "Мониторинг транспорта" "Передаёт координаты, время наблюдения и доступные статусы транспорта." {
            tags "External"
        }
        telegram = softwareSystem "Мессенджер" "Дополнительный канал доставки уведомлений диспетчеру; конкретный сервис выбирается при реализации." {
            tags "External"
        }
        llmProvider = softwareSystem "Провайдер LLM API" "Генерирует ответ по вопросу и найденным фрагментам; конкретный провайдер не закреплён." {
            tags "External"
        }

        system = softwareSystem "Контроль грузовых перевозок" "Поддерживает диспетчера логистического оператора: контекст рейса, прогноз риска, регламенты и сопровождение решений через API ТМС." {
                web = container "Веб-приложение" "Рабочие представления диспетчера и аналитика: рейсы и точки, вопросы по регламентам, решения, документы и отчёты." "React, TypeScript"

                backend = container "Основной API" "Авторизация и доступ, рейсы и снимки, решения и запросы к ТМС, метаданные документов, координация событий и обращений к RAG." "Go, net/http" {
                    tags "Backend"
                httpApi = component "HTTP API" "Принимает запросы интерфейса; проверяет структуру сообщений; возвращает статусы и ошибки." "Go, net/http"
                accessGuard = component "Контроль доступа" "Проверяет сеанс, роль dispatcher или analyst и область доступа к объекту." "Go"
                tripService = component "Контекст рейса" "Версии плана, посещения, снимки и приоритетные ситуации." "Go"
                decisionService = component "Решения и операции ТМС" "Проверяет подтверждение и версию плана; регистрирует операцию и сопровождает её состояние." "Go"
                regulationService = component "Версии регламентов" "Загрузка, проверка, публикация и применимость версий; постановка заданий индексации." "Go"
                ragClient = component "Клиент RAG" "Передаёт разрешённые версии и контекст; проверяет источники ответа." "Go, HTTP client"
                tmsAdapter = component "Адаптер ТМС" "Преобразует контракт; отправляет подтверждённые запросы; сверяет неизвестный исход." "Go, HTTP client"
                eventWorker = component "Outbox и обработка событий" "Публикует зафиксированные задания; принимает прогнозы и статусы с контролем повторов." "Go, Kafka client"
                repository = component "Репозиторий и транзакции" "Операционные данные, решения, версии, аудит и outbox." "Go, SQL"

                }
                database = container "Операционная база данных" "Пользователи, рейсы и точки, снимки, прогнозы, версии документов, решения, запросы, аудит и outbox." "PostgreSQL" {
                    tags "Database"
                }

                kafka = container "Брокер событий" "События снимков рейсов, задания и результаты прогноза и индексации; развязывает API и фоновую обработку." "Apache Kafka" {
                    tags "Broker"
                }
                analytics = container "Аналитическое хранилище" "Аналитическая копия явно сохранённой истории для отчётов и подготовки обучающих выборок." "ClickHouse" {
                    tags "Database"
                }
                peerdb = container "Репликация данных" "Переносит изменения выбранных таблиц PostgreSQL в ClickHouse; не создаёт историю, отсутствующую в источнике." "PeerDB"

                prediction = container "Прогноз задержки" "Обрабатывает снимки и возвращает доступные вероятности задержки с идентификаторами объектов, снимка и версии модели." "Python, CatBoost"
                training = container "Пакетное обучение" "Готовит выборки, обучает и оценивает модель; сохраняет версионированные артефакты для отдельного управляемого внедрения." "Python, CatBoost, scikit-learn"
                indexing = container "Индексация регламентов" "Обрабатывает версии PDF, DOCX и XML, создаёт фрагменты и эмбеддинги, публикует результат индексации." "Python, Sentence Transformers"
                rag = container "RAG-сервис" "Получает разрешённый контекст от API, ищет фрагменты и запрашивает текстовый ответ с источниками у LLM." "Python, FastAPI, Sentence Transformers"
                vectors = container "Векторный индекс" "Векторы и тексты фрагментов, идентификаторы документов и версий, получателей и мест приёмки." "Qdrant" {
                    tags "Database"
                }
                objects = container "Хранилище файлов и моделей" "Оригиналы регламентов, схемы признаков, модели и отчёты обучения; доступ через S3 API." "SeaweedFS, S3 API" {
                    tags "Storage"
                }
        }

        // L1: ответ на запрос описывается той же связью, а не отдельной стрелкой к пользователю.
        dispatcher -> system "Контролирует рейсы и точки, получает рекомендации и подтверждает действия" "HTTPS"
        analyst -> system "Загружает регламенты и получает отчёты по перевозкам и прогнозам" "HTTPS"
        tms -> system "Передаёт изменения планов, статусы и фактические результаты" "HTTPS / JSON"
        system -> tms "Читает доступный контекст и передаёт подтверждённые запросы изменений" "HTTPS / JSON"
        telematics -> system "Передаёт координаты и время наблюдения" "HTTPS / JSON"
        system -> telegram "Передаёт уведомления диспетчеру" "HTTPS / Bot API"
        system -> llmProvider "Запрашивает ответ по разрешённому контексту регламентов" "HTTPS / JSON"
        telegram -> dispatcher "Доставляет уведомление" "Канал мессенджера"

        // L2: те же пользователи и внешние системы, 12 контейнеров общей архитектуры.
        dispatcher -> web "Рассматривает рейсы и точки, вопросы, рекомендации и результаты действий" "HTTPS"
        analyst -> web "Загружает и проверяет регламенты, просматривает отчёты" "HTTPS"
        web -> backend "Передаёт пользовательские запросы, решения и файлы; получает данные и статусы" "HTTPS / JSON, multipart"
        tms -> backend "Передаёт планы, точки, обновления и фактические результаты" "HTTPS / JSON"
        telematics -> backend "Передаёт координаты и время наблюдения" "HTTPS / JSON"
        backend -> tms "Читает контекст, передаёт изменения и запросы переноса, уточняет результат" "HTTPS / JSON"
        backend -> database "Транзакционно сохраняет данные, решения, аудит и outbox; читает операционное состояние" "PostgreSQL wire protocol / TCP"
        backend -> objects "Сохраняет оригиналы регламентов и читает разрешённые источники" "S3 API / HTTPS"
        backend -> kafka "Публикует снимки и задания; получает прогнозы и статусы индексации" "Kafka protocol / TCP"
        prediction -> kafka "Читает снимки рейсов; публикует прогнозы с версиями" "Kafka protocol / TCP"
        indexing -> kafka "Читает задания индексации; публикует результат обработки версии" "Kafka protocol / TCP"
        peerdb -> database "Читает изменения выбранных таблиц через CDC" "PostgreSQL logical replication / TCP"
        peerdb -> analytics "Реплицирует выбранные данные через коннектор ClickHouse" "ClickHouse connector / TCP"
        backend -> analytics "Получает агрегаты для отчётов; учитывает задержку репликации" "ClickHouse native protocol / TCP"
        prediction -> objects "Загружает утверждённую версию модели и схему признаков" "S3 API / HTTPS"
        training -> analytics "Читает историю снимков и фактических результатов для обучения" "ClickHouse native protocol / TCP"
        training -> objects "Сохраняет модели, схемы признаков и результаты оценки" "S3 API / HTTPS"
        indexing -> objects "Читает оригинал конкретной версии регламента" "S3 API / HTTPS"
        indexing -> vectors "Записывает фрагменты, векторы и метаданные версий" "HTTP / JSON"
        backend -> rag "Передаёт вопрос, контекст и разрешённые версии; получает ответ и источники" "HTTP / JSON"
        rag -> vectors "Ищет фрагменты по разрешённым получателям, местам приёмки и версиям" "HTTP / JSON"
        rag -> llmProvider "Запрашивает текст ответа по найденным фрагментам" "HTTPS / JSON"
        backend -> telegram "Передаёт разрешённые уведомления диспетчеру" "HTTPS / Bot API"
        // Связь telegram -> dispatcher определена один раз и видна на обоих уровнях.

        web -> httpApi "Вызывает прикладные операции" "HTTPS / JSON, multipart"
        httpApi -> accessGuard "Проверяет роль и объект" "Go call"
        httpApi -> tripService "Читает контекст рейса" "Go call"
        httpApi -> decisionService "Подтверждает решение; читает состояние операции" "Go call"
        httpApi -> regulationService "Управляет версиями документов" "Go call"
        httpApi -> ragClient "Запрашивает ответ по разрешённым источникам" "Go call"
        tripService -> repository "Читает и сохраняет рейсы и снимки" "Go call"
        decisionService -> repository "Сохраняет решение, операцию и аудит транзакционно" "Go call"
        decisionService -> tmsAdapter "Отправляет запрос; сверяет исход" "Go call"
        regulationService -> repository "Сохраняет метаданные, публикацию и outbox" "Go call"
        regulationService -> objects "Сохраняет оригинал версии" "S3 API / HTTPS"
        ragClient -> rag "Передаёт вопрос и разрешённый контекст" "HTTP / JSON"
        tmsAdapter -> tms "Передаёт request_id и ключ; проверяет внешний статус" "HTTPS / JSON"
        eventWorker -> repository "Читает outbox; сохраняет результаты и обработанные события" "Go call"
        eventWorker -> kafka "Публикует задания и читает результаты" "Kafka protocol / TCP"
        repository -> database "Выполняет запросы и транзакции" "PostgreSQL wire protocol / TCP"

        deploymentEnvironment "Prototype" {
            deploymentNode "Рабочее место" "Компьютер диспетчера или аналитика" "Браузер, 1920x1080" {
                containerInstance web
            }
            deploymentNode "H1 — учебный стенд" "4 vCPU, 8 ГБ RAM; 20 ГБ; без GPU. PH-01, PH-02, PH-05" "Docker host, Linux" {
                infrastructureNode "HTTPS reverse proxy" "Точка входа и выдача web; инфраструктурный элемент" "HTTPS 443"
                deploymentNode "Процессы приложения" "Один стенд; группы не являются отдельными ВМ" "Контейнеры / процессы" {
                    containerInstance backend
                    containerInstance prediction
                    containerInstance indexing
                    containerInstance rag
                    containerInstance training
                }
                deploymentNode "Данные и обмен" "Постоянные тома; конкуренция за ресурсы измеряется" "Контейнеры" {
                    containerInstance database
                    containerInstance kafka
                    containerInstance analytics
                    containerInstance peerdb
                    containerInstance vectors
                    containerInstance objects
                }
                infrastructureNode "Симулятор ТМС" "Воспроизведение исторических рейсов и исходов; реализация внешней зависимости tms" "HTTP / JSON"
                infrastructureNode "Отдельный резервный том" "PH-10; проверка восстановления при отключённом томе БД; общий физический узел" "Файловый том"
            }
        }
    }

    views {
        systemContext system "L1_Context" {
            include *
            autoLayout lr
            title "L1 — системный контекст — backend"
            description "Два пользователя, четыре внешние системы и восемь связей. Внутренние контейнеры скрыты."
        }
        container system "L2_Containers" {
            include *
            autoLayout tb
            title "L2 — контейнеры общей системы — backend"
            description "Общие 12 контейнеров проекта; основной API выделен как центр операционной логики."
        }

        component backend "L3_Backend" {
            title "L3 — компоненты Go API"
            include *
            autoLayout lr
        }
        container system "L2_BackendFocus" {
            title "L2 — сегмент основного Go API"
            description "Фокус на прикладной границе, операционной БД, событиях, RAG и внешней ТМС. Полный состав системы показан отдельно на L2_Containers."
            include web backend database kafka rag objects tms
            autoLayout tb
        }
        systemLandscape "L0_Landscape" {
            title "L0 — backend в окружении логистического оператора"
            include *
            autoLayout lr
        }
        dynamic backend "Dynamic_TmsDecision" {
            title "Подтверждение решения и обмен с ТМС — успешная ветвь"
            web -> httpApi "Передаёт подтверждённое решение"
            httpApi -> accessGuard "Проверяет роль dispatcher и объект"
            httpApi -> decisionService "Проверяет версию плана и параметры"
            decisionService -> repository "Транзакционно сохраняет решение и созданную операцию"
            decisionService -> tmsAdapter "Передаёт зарегистрированную операцию"
            tmsAdapter -> tms "Отправляет запрос с ключом идемпотентности"
            decisionService -> repository "Сохраняет полученный внешний статус и аудит"
            httpApi -> decisionService "Запрашивает сохранённое состояние"
            autoLayout lr
        }
        deployment system "Prototype" "Deployment_Backend" {
            title "Прототип — backend и зависимости на одном стендовом узле"
            include *
            exclude "relationship==*"
            autoLayout tb
        }

        styles {
            element "Deployment Node" {
                background "#f5f7fa"
                color "#21354b"
                stroke "#9aa8b7"
                fontSize 22
            }
            element "Infrastructure Node" {
                background "#e5e9ef"
                color "#21354b"
                fontSize 22
            }
            element "Element" {
                color "#ffffff"
                background "#336699"
            }
            element "Person" {
                shape Person
                background "#17324d"
            }
            element "External" {
                background "#6b7280"
            }
            element "Backend" {
                background "#0f766e"
                stroke "#064e3b"
                border Solid
            }
            element "Database" {
                shape Cylinder
                background "#496579"
            }
            element "Storage" {
                shape Cylinder
                background "#496579"
            }
            element "Broker" {
                background "#785c3d"
            }
            relationship "Relationship" {
                color "#596579"
            }
        }
    }
}
