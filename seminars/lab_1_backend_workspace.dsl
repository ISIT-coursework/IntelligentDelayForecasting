workspace "Контроль грузовых перевозок — lab_1 backend" "Общая архитектура проекта с акцентом на Go API, операционные данные, события и интеграции. Уровни C4 L1 и L2." {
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
            group "Пользовательский интерфейс" {
                web = container "Веб-приложение" "Рабочие представления диспетчера и аналитика: рейсы и точки, вопросы по регламентам, решения, документы и отчёты." "React, TypeScript"
            }

            group "Серверное ядро" {
                backend = container "Основной API" "Авторизация и доступ, рейсы и снимки, решения и запросы к ТМС, метаданные документов, координация событий и обращений к RAG." "Go, net/http" {
                    tags "Backend"
                }
                database = container "Операционная база данных" "Пользователи, рейсы и точки, снимки, прогнозы, версии документов, решения, запросы, аудит и outbox." "PostgreSQL" {
                    tags "Database"
                }
            }

            group "События и аналитика" {
                kafka = container "Брокер событий" "События снимков рейсов, задания и результаты прогноза и индексации; развязывает API и фоновую обработку." "Apache Kafka" {
                    tags "Broker"
                }
                analytics = container "Аналитическое хранилище" "Аналитическая копия явно сохранённой истории для отчётов и подготовки обучающих выборок." "ClickHouse" {
                    tags "Database"
                }
                peerdb = container "Репликация данных" "Переносит изменения выбранных таблиц PostgreSQL в ClickHouse; не создаёт историю, отсутствующую в источнике." "PeerDB"
            }

            group "ML и RAG" {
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
    }

    views {
        systemContext system "L1_Context" {
            include *
            autoLayout lr
            title "Lab 1 — системный контекст — backend"
            description "Два пользователя, четыре внешние системы и восемь связей. Внутренние контейнеры скрыты."
        }
        container system "L2_Containers" {
            include *
            autoLayout lr
            title "Lab 1 — контейнеры — backend"
            description "Общие 12 контейнеров проекта; основной API выделен как центр операционной логики."
        }

        styles {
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
