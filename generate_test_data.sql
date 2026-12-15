DO $$ BEGIN
    IF current_database() <> 'university_local' OR EXISTS (SELECT 1 FROM form_responses) THEN
        RAISE EXCEPTION 'Demo surveys require an empty university_local';
    END IF;
END $$;
SELECT setseed(0.42);

-- Детерминированное равномерное число в (0, 1) по ключу, не затрагивает random().
CREATE FUNCTION pg_temp.hu(k text) RETURNS double precision
LANGUAGE sql IMMUTABLE AS $f$
    SELECT (('x' || substr(md5('score26:' || k), 1, 8))::bit(32)::bigint + 0.5) / 4294967296.0
$f$;

DO $$
DECLARE
    i INTEGER;
    random_age INTEGER;
    random_gender TEXT;
    random_city TEXT;
    random_score INTEGER;
    score_seg DOUBLE PRECISION;
    score_a DOUBLE PRECISION;
    score_b DOUBLE PRECISION;
    score_z DOUBLE PRECISION;
    rt_form DOUBLE PRECISION;
    pool_n INTEGER;
    target_thr INTEGER;
    target_total DOUBLE PRECISION;
    grade10 DOUBLE PRECISION;
    rt1_score INTEGER;
    rt2_score INTEGER;
    random_grade DECIMAL;
    random_budget_importance INTEGER;
    random_dormitory_importance INTEGER;
    random_distance_importance INTEGER;
    random_lang TEXT;
    random_familiar TEXT;
    random_job TEXT;
    random_project TEXT;
    random_interest TEXT;
    random_task TEXT;
    random_benefits TEXT;
    random_study_format TEXT;
    random_direction TEXT;
BEGIN
    FOR i IN 1..167 LOOP
        -- Возраст 18-25
        random_age := 18 + floor(random() * 8);
        
        -- Пол (55% женский)
        IF random() < 0.55 THEN random_gender := 'Женский'; ELSE random_gender := 'Мужской'; END IF;
        
        -- Город (60% Минск)
        IF random() < 0.6 THEN random_city := 'Минск';
        ELSE
            CASE floor(random() * 6)
                WHEN 0 THEN random_city := 'Гомель';
                WHEN 1 THEN random_city := 'Гродно';
                WHEN 2 THEN random_city := 'Витебск';
                WHEN 3 THEN random_city := 'Могилёв';
                WHEN 4 THEN random_city := 'Брест';
                ELSE random_city := 'Новополоцк';
            END CASE;
        END IF;
        
        -- Балл ЦТ и ЦЭ считается ниже, когда известны направление и аттестат.
        -- random() вызывается один раз, как раньше, чтобы остальные поля не сдвинулись.
        PERFORM random();

        -- Аттестат (6.0-10.0)
        random_grade := 6.0 + (random() * 4.0);
        
        -- Важность факторов (для ранжирования)
        random_budget_importance := 1 + floor(random() * 10);
        random_dormitory_importance := 1 + floor(random() * 10);
        random_distance_importance := 1 + floor(random() * 10);
        
        -- Направление (для Тьюки)
        CASE floor(random() * 6)
            WHEN 0 THEN random_direction := 'Backend';
            WHEN 1 THEN random_direction := 'Frontend';
            WHEN 2 THEN random_direction := 'DataScience';
            WHEN 3 THEN random_direction := 'DevOps';
            WHEN 4 THEN random_direction := 'Mobile';
            ELSE random_direction := 'Embedded';
        END CASE;
        
        -- Язык программирования
        CASE floor(random() * 6)
            WHEN 0 THEN random_lang := 'Python';
            WHEN 1 THEN random_lang := 'JavaScript/TypeScript';
            WHEN 2 THEN random_lang := 'Go / Java / C#';
            WHEN 3 THEN random_lang := 'Swift / Kotlin';
            WHEN 4 THEN random_lang := 'C / C++';
            ELSE random_lang := 'Bash / Python (автоматизация, скрипты)';
        END CASE;
        
        -- С чем уже знакомы
        CASE floor(random() * 7)
            WHEN 0 THEN random_familiar := 'Python (pandas, numpy, sklearn)';
            WHEN 1 THEN random_familiar := 'HTML/CSS, JavaScript (React/Vue)';
            WHEN 2 THEN random_familiar := 'Docker, Linux командная строка';
            WHEN 3 THEN random_familiar := 'SQL, PostgreSQL/MySQL, API';
            WHEN 4 THEN random_familiar := 'Swift/Kotlin, Android Studio/Xcode';
            ELSE random_familiar := 'C/C++, Arduino, работа с GPIO';
        END CASE;
        
        -- Должность
        IF random_direction = 'DataScience' THEN random_job := 'Data Scientist';
        ELSIF random_direction = 'Frontend' THEN random_job := 'Frontend-разработчик';
        ELSIF random_direction = 'DevOps' THEN random_job := 'DevOps / SRE инженер';
        ELSIF random_direction = 'Backend' THEN random_job := 'Backend-разработчик';
        ELSIF random_direction = 'Mobile' THEN random_job := 'Mobile-разработчик (iOS/Android)';
        ELSE random_job := 'Embedded / IoT разработчик';
        END IF;
        
        -- Проект
        CASE floor(random() * 6)
            WHEN 0 THEN random_project := 'Анализировал данные (CSV, Excel, графики)';
            WHEN 1 THEN random_project := 'Делал сайт или лендинг';
            WHEN 2 THEN random_project := 'Поднимал сервер с нуля';
            WHEN 3 THEN random_project := 'Писал Telegram бота';
            WHEN 4 THEN random_project := 'Делал мобильное приложение';
            ELSE random_project := 'Собирал робота на Arduino';
        END CASE;
        
        -- Интерес
        CASE floor(random() * 6)
            WHEN 0 THEN random_interest := 'Данные, статистика, ML-модели';
            WHEN 1 THEN random_interest := 'UI, верстка, анимация';
            WHEN 2 THEN random_interest := 'Серверы, сети, CI/CD';
            WHEN 3 THEN random_interest := 'Бизнес-логика, архитектура';
            WHEN 4 THEN random_interest := 'iOS/Android';
            ELSE random_interest := 'C++, микроконтроллеры, IoT';
        END CASE;
        
        -- Задача
        CASE floor(random() * 6)
            WHEN 0 THEN random_task := 'Обучить модель';
            WHEN 1 THEN random_task := 'Сделать адаптивный сайт с нуля';
            WHEN 2 THEN random_task := 'Настроить CI/CD, чтобы код автоматически улетал на сервер после пуша';
            WHEN 3 THEN random_task := 'Спроектировать базу данных и написать API для интернет-магазина';
            WHEN 4 THEN random_task := 'Сделать приложение для iOS/Android с картой и геолокацией';
            ELSE random_task := 'Написать прошивку для умного замка на Arduino';
        END CASE;
        
        -- Формат обучения: 70% очный, 30% заочный
        IF random() < 0.7 THEN random_study_format := 'Очный (дневной)'; ELSE random_study_format := 'Заочный'; END IF;
        
        -- Льготы (10% с льготами)
        IF random() < 0.1 THEN
            CASE floor(random() * 5)
                WHEN 0 THEN random_benefits := 'Золотая медаль (школа)';
                WHEN 1 THEN random_benefits := 'Серебряная медаль (школа)';
                WHEN 2 THEN random_benefits := 'Победитель/призёр республиканской олимпиады';
                WHEN 3 THEN random_benefits := 'Победитель(1 диплом) областной олимпиады';
                ELSE random_benefits := 'Спортивные разряды (от 1 взрослого разряда)';
            END CASE;
        ELSE
            random_benefits := 'У меня нет льгот';
        END IF;
        
        -- Баллы привязаны к проходным баллам специальностей выбранного направления:
        -- кто-то еле набирает порог, кто-то проходит с большим запасом, кто-то не добирает.
        -- Всё считается через md5, поток random() не меняется.
        SELECT count(*) INTO pool_n FROM specialties
         WHERE direction = random_direction AND study_format = 'fulltime' AND pass_score_budget > 0;
        target_thr := NULL;
        IF pool_n > 0 THEN
            SELECT pass_score_budget INTO target_thr FROM specialties
             WHERE direction = random_direction AND study_format = 'fulltime' AND pass_score_budget > 0
             ORDER BY id OFFSET floor(pg_temp.hu('t:' || i || ':pick') * pool_n)::INTEGER LIMIT 1;
        END IF;
        grade10 := round(random_grade, 1)::DOUBLE PRECISION * 10;
        score_seg := pg_temp.hu(i || ':seg');
        score_a   := pg_temp.hu(i || ':a');
        score_b   := pg_temp.hu(i || ':b');
        score_z   := sqrt(-2 * ln(score_a)) * cos(2 * pi() * score_b);
        IF target_thr IS NULL THEN
            target_total := 300 + 40 * score_z;
        ELSIF score_seg < 0.12 THEN
            target_total := target_thr - (40 + score_a * 70);   -- сильно не добирают
        ELSIF score_seg < 0.30 THEN
            target_total := target_thr - (1 + score_a * 14);    -- чуть не добирают
        ELSIF score_seg < 0.55 THEN
            target_total := target_thr + score_a * 8;           -- еле набирают порог
        ELSIF score_seg < 0.80 THEN
            target_total := target_thr + 8 + score_a * 27;      -- проходят с запасом
        ELSE
            target_total := target_thr + 35 + score_a * 55;     -- сильные, с большим запасом
        END IF;
        random_score := greatest(0, least(300, round(target_total - grade10)));

        -- РТ-1 и РТ-2 студента (синтетика, шкала 0-300, как у суммы ЦТ и ЦЭ).
        -- Общая для двух этапов подготовка + свой шум на каждом этапе,
        -- РТ-1 в среднем ниже РТ-2, у части студентов случайные срывы или взлёты.
        rt_form := sqrt(-2 * ln(pg_temp.hu('rt:' || i || ':fa'))) * cos(2 * pi() * pg_temp.hu('rt:' || i || ':fb')) * 14;
        rt1_score := round(random_score - 16 + rt_form
            + sqrt(-2 * ln(pg_temp.hu('rt:' || i || ':1a'))) * cos(2 * pi() * pg_temp.hu('rt:' || i || ':1b')) * 16
            + CASE WHEN pg_temp.hu('rt:' || i || ':1o') < 0.10
                   THEN (CASE WHEN pg_temp.hu('rt:' || i || ':1d') < 0.5 THEN -1 ELSE 1 END) * (30 + pg_temp.hu('rt:' || i || ':1m') * 40)
                   ELSE 0 END);
        rt2_score := round(random_score - 7 + rt_form
            + sqrt(-2 * ln(pg_temp.hu('rt:' || i || ':2a'))) * cos(2 * pi() * pg_temp.hu('rt:' || i || ':2b')) * 11
            + CASE WHEN pg_temp.hu('rt:' || i || ':2o') < 0.10
                   THEN (CASE WHEN pg_temp.hu('rt:' || i || ':2d') < 0.5 THEN -1 ELSE 1 END) * (30 + pg_temp.hu('rt:' || i || ':2m') * 40)
                   ELSE 0 END);
        rt1_score := greatest(0, least(300, rt1_score));
        rt2_score := greatest(0, least(300, rt2_score));

        -- Вставка
        INSERT INTO form_responses (event_key, timestamp, raw_data) VALUES (
            'sample:2026:' || i,
            timestamptz '2026-07-01 12:00+03' - (random() * interval '30 days'),
            jsonb_build_object(
                'Ваш возраст?', random_age::TEXT,
                'Ваш пол?', random_gender,
                'В каком городе Вы живёте?', random_city,
                'Введите сумму баллов ЦТ и ЦЭ (0-300):', random_score::TEXT,
                'РТ-1 (сумма баллов, 0-300):', rt1_score::TEXT,
                'РТ-2 (сумма баллов, 0-300):', rt2_score::TEXT,
                'Введите средний балл аттестата:', round(random_grade, 1)::TEXT,
                'Насколько для Вас важно поступление на бюджетную форму обучения?', random_budget_importance::TEXT,
                'Насколько для Вас важно наличие общежития?', random_dormitory_importance::TEXT,
                'Насколько для Вас важна близость ВУЗа к дому?', random_distance_importance::TEXT,
                'Какой язык программирования Вам ближе?', random_lang,
                'С чем Вы уже знакомы?', random_familiar,
                'Кем Вы работаете или стажируетесь?', random_job,
                'Какой самый большой проект Вы уже делали?', random_project,
                'С чем Вам интереснее работать?', random_interest,
                'Какую задачу Вы бы выбрали?', random_task,
                'Какой формат обучения Вам подходит?', random_study_format,
                'Какие льготы или индивидуальные достижения у вас есть?', random_benefits,
                'Какое IT-направление вас интересует?', random_direction
            )
        );
    END LOOP;
END $$;