package app.emberlane.proxy;
import java.util.*;import java.util.regex.*;
/** All human-readable errors come from this fixed dictionary, never raw JNI/Tor/socket text. */
final class ProbeStage {
 static final long BIND_LIMIT=9500,CORE_BIND=9000,CONTROL=13000,ATTEMPT=47000,COUNTRY=24500,OVERALL=210000;
 static final Pattern B=Pattern.compile("(?:^|\\s)PROGRESS=([0-9]{1,3})(?:\\s|$)");
 static int progress(String phase){Matcher m=B.matcher(phase==null?"":phase);return m.find()?Math.min(100,Integer.parseInt(m.group(1))):-1;}
 static String text(String stage){switch(stage){case "binding":return "Запускаем проверку";case "files":return "Подготавливаем данные";case "transport":return "Подключаем транспорт";case "engine":return "Запускаем диагностическое соединение";case "control":return "Открываем канал управления";case "bootstrap":return "Строим маршрут для проверки";case "countries":return "Проверяем регионы";default:return "";}}
 static String explain(String c){switch(c){case "N01":return "Android не запустил службу проверки";case "N02":return "Не удалось подготовить локальные данные";case "N03":return "Не удалось запустить транспорт";case "N04":return "Android не запустил диагностическое соединение";case "N05":return "Не удалось открыть канал управления";case "N06":return "Маршрут не успел подключиться. Проверь доступ к сети";case "N07":return "Нет доступа к интернету";case "N08":return "Окончилось время проверки";case "N09":return "Предыдущая проверка ещё завершается";case "N10":return "Диагностическое соединение прервалось";case "R01":return "Не удалось выбрать выход";case "R02":return "Сервер проверки не ответил вовремя";case "R03":return "Сервер проверки не подтвердил выход";case "R04":return "Сертификат сервера не прошёл проверку";case "R05":return "Фактическая страна не совпала";case "R06":return "Не удалось определить страну выхода";case "R07":return "Ответ сервера не удалось проверить";case "R08":return "Не удалось открыть защищённое соединение";default:return "Проверка не завершена";}}
 static final class Failed extends Exception{final String code;Failed(String c){super(c);code=c;}}
}
