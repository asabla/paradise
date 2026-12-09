import { defineSchedule } from "eve/schedules";

// This cluster fixture records a scheduler tick without calling any service.
export default defineSchedule({
  cron: "* * * * *",
  run() {
    console.info("paradise-fixture-schedule");
  },
});
